package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/vinihss/quewe/services/quewe/internal/ports/auth"
)

type TokensHandler struct {
	store auth.Store
	auth  auth.Resolver
}

func NewTokensHandler(store auth.Store, resolver auth.Resolver) *TokensHandler {
	return &TokensHandler{store: store, auth: resolver}
}

func (h *TokensHandler) Register(api *http.ServeMux) {
	api.HandleFunc("POST /tokens", h.create)
}

type createTokenRequest struct {
	PrincipalID string `json:"principal_id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"` // worker|user
}

type createTokenResponse struct {
	PrincipalID string `json:"principal_id"`
	Token       string `json:"token"`
	Kind        string `json:"kind"`
}

// CreateToken generates a new API token for a principal.
// In this implementation, the caller must be authenticated (owner/admin context
// in dev stub, or bearer-authenticated principal). Token is returned once.
func (h *TokensHandler) create(w http.ResponseWriter, r *http.Request) {
	ctx := contextWithRequest(r.Context(), r)
	if _, err := h.auth.Resolve(ctx); err != nil {
		writeError(w, r, err)
		return
	}
	if h.store == nil {
		writeError(w, r, errAuthNotConfigured)
		return
	}
	var req createTokenRequest
	if err := decodeJSON(w, r, &req, maxJSONBodyBytes); err != nil {
		writeError(w, r, err)
		return
	}
	req.PrincipalID = strings.TrimSpace(req.PrincipalID)
	if req.PrincipalID == "" {
		writeError(w, r, errInvalidBody)
		return
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = "worker"
	}
	if kind != "worker" && kind != "user" {
		writeError(w, r, errInvalidBody)
		return
	}
	plain, hash, err := GenerateAPIToken()
	if err != nil {
		writeError(w, r, err)
		return
	}
	pid, err := h.store.EnsureToken(r.Context(), req.PrincipalID, req.Name, kind, hash)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(createTokenResponse{PrincipalID: pid, Token: plain, Kind: kind})
}
