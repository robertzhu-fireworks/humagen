// Package webhooktest supplies fixtures for webhook tests.
package webhooktest

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/google/uuid"
)

// GitHubDeliveryID maps a fixture label to a stable GitHub delivery UUID.
func GitHubDeliveryID(label string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(label)).String()
}

// GitHubEventID returns the SDK event ID for a signed fixture payload.
func GitHubEventID(body string) string {
	digest := sha256.Sum256([]byte("orchestration.github.webhook.id.v1\x00" + body))
	return "github:body:v1:" + hex.EncodeToString(digest[:])
}
