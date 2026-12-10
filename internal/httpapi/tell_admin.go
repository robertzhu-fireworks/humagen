package httpapi

import (
	"errors"
	"net/http"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/auth"
)

// tellAdmin raises one workspace alert to the caller's admins saying why
// their agents cannot answer (platform.TellAdmins). A second ask within a
// day raises nothing and says when the caller told them. A workspace whose
// agents can answer has nothing to tell: 409.
func (s *Server) tellAdmin(w http.ResponseWriter, r *http.Request, who auth.Principal) {
	told, err := s.P.TellAdmins(r.Context(), who)
	if errors.Is(err, platform.ErrReady) {
		fail(w, http.StatusConflict, "agents can answer: there is nothing to tell the admins")
		return
	}
	if err != nil {
		s.problem(w, err)
		return
	}
	ok(w, http.StatusOK, told)
}
