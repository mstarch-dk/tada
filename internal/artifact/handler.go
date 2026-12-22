package artifact

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"tada/internal/runtoken"
)

// Handler gives a sandbox the inputs of its step, and nothing else. Run and step
// come from the run token, and never from the request (threat T14):
//
//	GET /v1/artifacts       {"artifacts": [Ref, ...]}
//	GET /v1/artifacts/{id}  {"artifact": Ref, "content": {...}}
//
// It cannot write: what an agent makes is taken out of the sandbox and stored by
// orchestrator-worker.
type Handler struct {
	Store     *Store
	RunTokens string // file with the public keys of orchestrator-worker
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const list = "/v1/artifacts"
	name, one := strings.CutPrefix(r.URL.Path, list+"/")
	if r.Method != http.MethodGet || r.URL.Path != list && !one {
		answer(w, http.StatusNotFound, problem("only GET /v1/artifacts and GET /v1/artifacts/{id} are available"))
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		answer(w, http.StatusUnauthorized, problem("a run token is needed"))
		return
	}
	claims, err := runtoken.Verify(h.RunTokens, runtoken.Artifacts, token)
	if err != nil {
		log.Printf("artifacts: refused a request without a valid run token: %v", err)
		answer(w, http.StatusUnauthorized, problem("a valid run token is needed"))
		return
	}
	if !one {
		refs, err := h.Store.Inputs(r.Context(), claims.RunID, claims.StepID)
		if err != nil {
			h.fail(w, claims, err)
			return
		}
		answer(w, http.StatusOK, map[string]any{"artifacts": refs})
		return
	}
	id, err := uuid.Parse(name)
	if err != nil {
		h.fail(w, claims, ErrRefused)
		return
	}
	found, content, err := h.Store.Read(r.Context(), claims.RunID, claims.StepID, id)
	if err != nil {
		h.fail(w, claims, err)
		return
	}
	answer(w, http.StatusOK, map[string]any{"artifact": found, "content": content})
}

func (h *Handler) fail(w http.ResponseWriter, claims runtoken.Claims, err error) {
	log.Printf("artifacts: run %s, step %s: %v", claims.RunID, claims.StepID, err)
	for _, refused := range []error{ErrRefused, ErrNotActive, ErrNotBegun} {
		if errors.Is(err, refused) {
			answer(w, http.StatusForbidden, problem(refused.Error()))
			return
		}
	}
	answer(w, http.StatusServiceUnavailable, problem("the artifact cannot be read now"))
}

func problem(text string) map[string]string { return map[string]string{"error": text} }

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
