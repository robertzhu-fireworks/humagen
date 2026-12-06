package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/urmzd/humagen/pkg/state"
)

// ReassignOffline retains a person's inbox, including their private messages,
// marks, and derived counters, on a transaction-backed store with writers stopped.
func ReassignOffline(ctx context.Context, st state.Store, tenant, from, to string) (int, error) {
	rows, err := listAll(st, tenant, "", maxChanges+maxMessages*8)
	if err != nil {
		return 0, err
	}
	signatures := map[string]string{}
	var ops []state.Op
	count := 0
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		kind, _, _ := strings.Cut(row.Key, ":")
		old, raw, changed, err := migrateInboxContent(kind, row.Value, from, to)
		if err != nil {
			return 0, err
		}
		if old != nil {
			signatures[hash(old.before)] = old.after
		}
		if !changed {
			continue
		}
		key := row.Key
		switch kind {
		case "b":
			if old != nil {
				key = bucketKey(old.after)
			}
		case "k":
			var ref keyRef
			_ = json.Unmarshal(raw, &ref)
			key = keyKey(ref.Key)
		case "u":
			key = replaceInboxKeyPart(key, hash(from), hash(to), 2)
		case "h":
			key = replaceInboxKeyPart(key, hash(from), hash(to), 1)
		}
		ops = addInboxMove(ops, row, key, raw)
		count++
	}
	for _, row := range rows {
		kind, _, _ := strings.Cut(row.Key, ":")
		if kind != "o" && kind != "s" && kind != "y" {
			continue
		}
		key := replaceInboxKeyPart(row.Key, hash(from), hash(to), 1)
		raw := row.Value
		if kind == "y" {
			var snooze ownSnooze
			if json.Unmarshal(raw, &snooze) != nil {
				return 0, errors.New("invalid inbox snooze")
			}
			if next, ok := signatures[hash(snooze.Sig)]; ok {
				snooze.Sig = next
				raw, _ = json.Marshal(snooze)
			}
		} else if _, tail, ok := strings.Cut(key, ":"); ok {
			if _, sig, ok := strings.Cut(tail, ":"); ok {
				if next, ok := signatures[sig]; ok {
					key = replaceInboxKeyPart(key, sig, hash(next), 2)
				}
			}
		}
		if key != row.Key || string(raw) != string(row.Value) {
			ops = addInboxMove(ops, row, key, raw)
			count++
		}
	}
	if err := st.Write(ctx, namespace, ops...); err != nil {
		return 0, err
	}
	return count, nil
}

type inboxSignatureMove struct{ before, after string }

func migrateInboxContent(kind string, raw []byte, from, to string) (*inboxSignatureMove, []byte, bool, error) {
	var next any
	var change *inboxSignatureMove
	changed := false
	switch kind {
	case "a", "l":
		var message keptMessage
		if json.Unmarshal(raw, &message) != nil {
			return nil, nil, false, errors.New("invalid inbox message")
		}
		change, changed = migrateKeptMessage(&message, from, to)
		next = message
	case "b", "h", "z":
		// The bucket, hidden and snoozed indexes share the same representative
		// and signature fields. Keep their own counters and deadlines as-is.
		var fields map[string]json.RawMessage
		var rep keptMessage
		if json.Unmarshal(raw, &fields) != nil || json.Unmarshal(fields["rep"], &rep) != nil {
			return nil, nil, false, errors.New("invalid inbox representative")
		}
		change, changed = migrateKeptMessage(&rep, from, to)
		if change != nil {
			fields["sig"], _ = json.Marshal(change.after)
		}
		fields["rep"], _ = json.Marshal(rep)
		next = fields
	case "c":
		var entry storedChange
		if json.Unmarshal(raw, &entry) != nil {
			return nil, nil, false, errors.New("invalid inbox change")
		}
		if entry.By == from {
			entry.By, changed = to, true
		}
		// The chronological change stays in place. Its event author will use
		// the same person ID as the current copy of the message.
		next = entry
	case "u":
		var state mark
		if json.Unmarshal(raw, &state) != nil {
			return nil, nil, false, errors.New("invalid inbox reader mark")
		}
		if state.Subject == from {
			state.Subject, changed = to, true
		}
		next = state
	case "k":
		var ref keyRef
		if json.Unmarshal(raw, &ref) != nil {
			return nil, nil, false, errors.New("invalid inbox key reference")
		}
		if key, ok := migrateMentionKey(ref.Key, from, to); ok {
			ref.Key, changed = key, true
		}
		next = ref
	case "p":
		var post postedRec
		if json.Unmarshal(raw, &post) != nil {
			return nil, nil, false, errors.New("invalid inbox post counter")
		}
		if n, ok := post.By[from]; ok {
			if _, collision := post.By[to]; collision {
				return nil, nil, false, state.ErrConflict
			}
			post.By[to] = n
			delete(post.By, from)
			changed = true
		}
		next = post
	}
	if !changed {
		return change, raw, false, nil
	}
	encoded, err := json.Marshal(next)
	return change, encoded, true, err
}

func migrateKeptMessage(k *keptMessage, from, to string) (*inboxSignatureMove, bool) {
	m := k.message("")
	before := signature(m)
	changed := false
	move := func(s *string) {
		if *s == from {
			*s, changed = to, true
		}
	}
	move(&k.To)
	for i := range k.Audience {
		move(&k.Audience[i])
	}
	for i := range k.Excluded {
		move(&k.Excluded[i])
	}
	if k.From.Kind == "person" {
		move(&k.From.Name)
	}
	move(&k.From.ApprovedBy)
	for i := range k.Parts {
		if memory := k.Parts[i].Memory; memory != nil {
			move(&memory.Owner)
		}
	}
	if key, ok := migrateMentionKey(k.Key, from, to); ok {
		k.Key, changed = key, true
	}
	if after := signature(k.message("")); after != before {
		return &inboxSignatureMove{before, after}, changed
	}
	return nil, changed
}

func migrateMentionKey(key, from, to string) (string, bool) {
	prefix, ok := strings.CutSuffix(key, ":"+from)
	if ok && strings.HasPrefix(key, "mention:") {
		return prefix + ":" + to, true
	}
	return key, false
}

func replaceInboxKeyPart(key, old, next string, n int) string {
	parts := strings.Split(key, ":")
	if len(parts) > n && parts[n] == old {
		parts[n] = next
		return strings.Join(parts, ":")
	}
	return key
}

func addInboxMove(ops []state.Op, row state.Record, key string, raw []byte) []state.Op {
	if key == row.Key {
		return append(ops, state.PutAt(row.Tenant, key, raw, row.Version))
	}
	return append(ops, state.Create(row.Tenant, key, raw), state.DeleteAt(row.Tenant, row.Key, row.Version))
}
