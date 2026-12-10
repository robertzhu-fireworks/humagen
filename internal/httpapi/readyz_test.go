package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Clients tell a Humagen server from another process on the port by
// Humagen-Server, and warn about memory storage by Humagen-Storage.
func TestReadinessNamesTheServerAndItsStorage(t *testing.T) {
	for _, backend := range []string{"memory", "postgres"} {
		rec := httptest.NewRecorder()
		(&Server{StateBackend: backend}).readyz(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", backend, rec.Code)
		}
		if got := rec.Header().Get("Humagen-Server"); got != "1" {
			t.Fatalf("%s: Humagen-Server %q, want 1", backend, got)
		}
		if got := rec.Header().Get("Humagen-Storage"); got != backend {
			t.Fatalf("Humagen-Storage %q, want %q", got, backend)
		}
	}
}
