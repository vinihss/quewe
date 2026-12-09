package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/vinihss/quewe/services/quewe/internal/adapters/inbound/http/dto"
	appcaps "github.com/vinihss/quewe/services/quewe/internal/application/capabilities"
	"github.com/vinihss/quewe/services/quewe/internal/domain/capability"
	"github.com/vinihss/quewe/services/quewe/internal/ports/auth"
)

type CapabilitiesHandler struct {
	svc  *appcaps.Service
	auth auth.Resolver
}

func NewCapabilitiesHandler(svc *appcaps.Service, resolver auth.Resolver) *CapabilitiesHandler {
	return &CapabilitiesHandler{svc: svc, auth: resolver}
}

func (h *CapabilitiesHandler) Register(api *http.ServeMux) {
	api.HandleFunc("GET /capabilities", h.list)
	api.HandleFunc("POST /capabilities", h.create)
	api.HandleFunc("GET /capabilities/{name}", h.get)
	api.HandleFunc("PUT /capabilities/{name}", h.update)
	api.HandleFunc("DELETE /capabilities/{name}", h.delete)
	api.HandleFunc("POST /capabilities/sync", h.sync)
}

func (h *CapabilitiesHandler) principal(r *http.Request) (auth.Principal, error) {
	return h.auth.Resolve(contextWithRequest(r.Context(), r))
}

func (h *CapabilitiesHandler) list(w http.ResponseWriter, r *http.Request) {
	if _, err := h.principal(r); err != nil {
		writeError(w, r, err)
		return
	}
	cs, err := h.svc.List(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]dto.CapabilityResponse, 0, len(cs))
	for _, c := range cs {
		out = append(out, toCapabilityResponse(c))
	}
	writeJSON(w, http.StatusOK, dto.CapabilitiesListResponse{Capabilities: out})
}

func (h *CapabilitiesHandler) get(w http.ResponseWriter, r *http.Request) {
	if _, err := h.principal(r); err != nil {
		writeError(w, r, err)
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	c, err := h.svc.Get(r.Context(), name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCapabilityResponse(c))
}

func (h *CapabilitiesHandler) create(w http.ResponseWriter, r *http.Request) {
	if _, err := h.principal(r); err != nil {
		writeError(w, r, err)
		return
	}
	var req dto.CapabilityRequest
	if err := decodeJSON(w, r, &req, maxJSONBodyBytes); err != nil {
		writeError(w, r, err)
		return
	}
	c, err := h.svc.Create(r.Context(), appcaps.CreateInput{
		Name: req.Name, Description: req.Description, Category: req.Category,
		ExecutorType: req.ExecutorType, Handler: req.Handler, Enabled: req.Enabled,
		ContractSchema: req.ContractSchema, ParamsSchema: req.ParamsSchema, Defaults: req.Defaults,
		ConfigSchema: req.ConfigSchema, AllowedOverrides: req.AllowedOverrides,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCapabilityResponse(c))
}

func (h *CapabilitiesHandler) update(w http.ResponseWriter, r *http.Request) {
	if _, err := h.principal(r); err != nil {
		writeError(w, r, err)
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	var req dto.CapabilityRequest
	if err := decodeJSON(w, r, &req, maxJSONBodyBytes); err != nil {
		writeError(w, r, err)
		return
	}
	if req.Name == "" {
		req.Name = name
	}
	c, err := h.svc.Update(r.Context(), appcaps.UpdateInput{
		Name: name, Description: optStr(req.Description), Category: optStr(req.Category), Enabled: req.Enabled, Handler: optStr(req.Handler),
		ContractSchema: req.ContractSchema, ParamsSchema: req.ParamsSchema, Defaults: req.Defaults,
		ConfigSchema: req.ConfigSchema, AllowedOverrides: req.AllowedOverrides,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCapabilityResponse(c))
}

func (h *CapabilitiesHandler) delete(w http.ResponseWriter, r *http.Request) {
	if _, err := h.principal(r); err != nil {
		writeError(w, r, err)
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if err := h.svc.Delete(r.Context(), name); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *CapabilitiesHandler) sync(w http.ResponseWriter, r *http.Request) {
	p, err := h.principal(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req dto.CapabilitySyncRequest
	if err := decodeJSON(w, r, &req, maxJSONBodyBytes); err != nil {
		writeError(w, r, err)
		return
	}
	workerID := strings.TrimSpace(req.WorkerID)
	if workerID == "" {
		workerID = p.ID
	}
	out, err := h.svc.Sync(r.Context(), appcaps.SyncInput{WorkerID: workerID, Capabilities: req.Capabilities})
	if err != nil {
		writeError(w, r, err)
		return
	}
	resp := dto.CapabilitySyncResponse{Capabilities: make([]dto.CapabilitySyncItem, 0, len(out.Capabilities))}
	for _, c := range out.Capabilities {
		resp.Capabilities = append(resp.Capabilities, dto.CapabilitySyncItem{
			Name: c.Name, Version: c.Version, Description: c.Description, Category: c.Category,
			ExecutorType: c.ExecutorType, Handler: c.Handler, Enabled: c.Enabled,
			ContractSchema: c.ContractSchema, ParamsSchema: c.ParamsSchema, Defaults: c.Defaults,
			ConfigSchema: c.ConfigSchema, AllowedOverrides: c.AllowedOverrides, Params: c.Params, Overrides: c.Overrides,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

func toCapabilityResponse(c capability.Capability) dto.CapabilityResponse {
	return dto.CapabilityResponse{
		ID: c.ID, Name: c.Name, Description: c.Description, Category: c.Category, Builtin: c.Builtin, Enabled: c.Enabled, Version: c.Version,
		ExecutorType: c.ExecutorType, Handler: c.Handler, ContractSchema: c.ContractSchema, ParamsSchema: c.ParamsSchema, Defaults: c.Defaults,
		ConfigSchema: c.ConfigSchema, AllowedOverrides: c.AllowedOverrides, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func optStr(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

var _ = json.Marshal
