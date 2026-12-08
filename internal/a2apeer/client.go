// Package a2apeer sends bounded, text-only A2A 1.0 requests to configured peers.
package a2apeer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/urmzd/humagen-sdk/netguard"
	"github.com/urmzd/humagen/pkg/state"
)

const (
	receipts      = "a2a_sends"
	requestTime   = 20 * time.Second
	responseLimit = 128 << 10
	textLimit     = 16 << 10
	taskPolls     = 6
	taskInterval  = time.Second
)

var errUnknown = errors.New("A2A send may have reached the peer. This call will not send it again")

// Client sends a message at most once per key, even if a worker exits before
// saving the response. A caller owns authorization and the peer binding.
type Client struct {
	http  *http.Client
	store state.Store
}

func New(store state.Store) *Client {
	if store == nil {
		store = state.NewMemory()
	}
	return &Client{http: netguard.Client(netguard.PublicOnly, netguard.WithMaxRedirects(0)), store: store}
}

type Result struct {
	MessageID string `json:"message_id"`
	TaskID    string `json:"task_id,omitempty"`
	ContextID string `json:"context_id,omitempty"`
	State     string `json:"state,omitempty"`
	Text      string `json:"text,omitempty"`
}

type receipt struct {
	Binding [32]byte `json:"binding"`
	Result  Result   `json:"result"`
}

// Send reserves the delivery key before opening a connection. A transport or
// service that fails after accepting a message can leave the outcome unknown.
// A repeated call never retries that send based on the failure alone.
func (c *Client) Send(ctx context.Context, tenant, messageID, endpoint, token, text string) (Result, error) {
	if token == "" || len(token) > 16384 || strings.ContainsAny(token, " \t\r\n") {
		return Result{}, errors.New("A2A peer credential unavailable")
	}
	entry := receipt{Binding: sha256.Sum256([]byte(endpoint + "\x00" + text))}
	pending, _ := json.Marshal(entry)
	err := c.store.Write(ctx, receipts, state.Create(tenant, messageID, pending))
	if errors.Is(err, state.ErrConflict) {
		raw, err := c.store.Get(ctx, receipts, tenant, messageID)
		var stored receipt
		if err != nil || json.Unmarshal(raw, &stored) != nil || stored.Binding != entry.Binding || stored.Result.MessageID != messageID {
			return Result{}, errUnknown
		}
		return stored.Result, nil
	}
	if err != nil {
		return Result{}, errors.New("A2A send could not reserve its delivery key")
	}

	requestCtx, cancel := context.WithTimeout(ctx, requestTime)
	defer cancel()
	result, err := c.send(requestCtx, messageID, endpoint, token, text)
	if err != nil {
		return Result{}, err
	}
	entry.Result = result
	raw, _ := json.Marshal(entry)
	if err := c.store.Write(ctx, receipts, state.PutAt(tenant, messageID, raw, 1)); err != nil {
		return Result{}, errUnknown
	}
	return result, nil
}

type part struct {
	Text string `json:"text"`
}

type message struct {
	MessageID string `json:"messageId"`
	Role      string `json:"role"`
	Parts     []part `json:"parts"`
}

type task struct {
	ID        string `json:"id"`
	ContextID string `json:"contextId"`
	Status    struct {
		State   string   `json:"state"`
		Message *message `json:"message"`
	} `json:"status"`
	Artifacts []struct {
		Parts []part `json:"parts"`
	} `json:"artifacts"`
}

func (t task) working() bool {
	return t.Status.State == "TASK_STATE_SUBMITTED" || t.Status.State == "TASK_STATE_WORKING"
}

func (t task) result(messageID string) Result {
	var parts []part
	for _, artifact := range t.Artifacts {
		parts = append(parts, artifact.Parts...)
	}
	if len(parts) == 0 && t.Status.Message != nil {
		parts = t.Status.Message.Parts
	}
	return Result{MessageID: messageID, TaskID: t.ID, ContextID: t.ContextID, State: t.Status.State, Text: plainText(parts)}
}

func plainText(parts []part) string {
	var out strings.Builder
	for _, p := range parts {
		if p.Text == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		if remaining := textLimit - out.Len(); len(p.Text) > remaining {
			out.WriteString(strings.ToValidUTF8(p.Text[:remaining], ""))
			break
		}
		out.WriteString(p.Text)
		if out.Len() >= textLimit {
			break
		}
	}
	return out.String()
}

func (c *Client) send(ctx context.Context, id, endpoint, token, text string) (Result, error) {
	var response struct {
		Task    *task    `json:"task"`
		Message *message `json:"message"`
	}
	params := map[string]any{
		"message":       message{MessageID: id, Role: "ROLE_USER", Parts: []part{{Text: text}}},
		"configuration": map[string]any{"acceptedOutputModes": []string{"text/plain"}, "returnImmediately": true},
	}
	if err := c.rpc(ctx, endpoint, token, id, "SendMessage", params, &response); err != nil {
		return Result{}, errUnknown
	}
	switch {
	case response.Message != nil && response.Task == nil:
		return Result{MessageID: id, Text: plainText(response.Message.Parts)}, nil
	case response.Task != nil && response.Message == nil && validTask(*response.Task):
		current := *response.Task
		for i := 0; i < taskPolls && current.working(); i++ {
			if !wait(ctx, taskInterval) {
				break
			}
			var next task
			pollID := fmt.Sprintf("%s-%d", id, i+1)
			if err := c.rpc(ctx, endpoint, token, pollID, "GetTask", map[string]string{"id": current.ID}, &next); err != nil ||
				!validTask(next) || next.ID != current.ID || next.ContextID != current.ContextID {
				break
			}
			current = next
		}
		return current.result(id), nil
	default:
		return Result{}, errUnknown
	}
}

func validTask(t task) bool {
	if t.ID == "" || len(t.ID) > 256 || t.ContextID == "" || len(t.ContextID) > 256 {
		return false
	}
	switch t.Status.State {
	case "TASK_STATE_SUBMITTED", "TASK_STATE_WORKING", "TASK_STATE_COMPLETED", "TASK_STATE_FAILED", "TASK_STATE_CANCELED",
		"TASK_STATE_INPUT_REQUIRED", "TASK_STATE_REJECTED", "TASK_STATE_AUTH_REQUIRED":
		return true
	default:
		return false
	}
}

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (c *Client) rpc(ctx context.Context, endpoint, token, id, method string, params, result any) error {
	badResponse := errors.New("invalid A2A peer response")
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("A2A-Version", "1.0")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || err != nil || media != "application/json" {
		return badResponse
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit+1))
	if err != nil || len(raw) > responseLimit {
		return badResponse
	}
	var envelope struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      string          `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.JSONRPC != "2.0" || envelope.ID != id || len(envelope.Error) != 0 ||
		len(envelope.Result) == 0 || json.Unmarshal(envelope.Result, result) != nil {
		return badResponse
	}
	return nil
}
