package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/vinihss/quewe/services/quewe/internal/adapters/inbound/http/dto"
	"github.com/vinihss/quewe/services/quewe/internal/application/consuming"
	"github.com/vinihss/quewe/services/quewe/internal/application/leasing"
	"github.com/vinihss/quewe/services/quewe/internal/ports/auth"
)

type ExecutionsBrokerHandler struct {
	consuming *consuming.Service
	leasing   *leasing.Service
	auth      auth.Resolver
}

func NewExecutionsBrokerHandler(c *consuming.Service, l *leasing.Service, resolver auth.Resolver) *ExecutionsBrokerHandler {
	return &ExecutionsBrokerHandler{consuming: c, leasing: l, auth: resolver}
}

// Register mounts broker/lease protocol routes on the versioned API mux.
// Contract: contracts/task/openapi.yaml (tag: Broker).
func (h *ExecutionsBrokerHandler) Register(api *http.ServeMux) {
	api.HandleFunc("POST /executions/{id}/heartbeat", h.renew)
	api.HandleFunc("POST /executions/{id}/result", h.finish)
	api.HandleFunc("POST /executions/{id}/ack", h.ack)
	api.HandleFunc("POST /executions/{id}/nack", h.nack)
	api.HandleFunc("POST /executions/{id}/cancel", h.cancel)
}

type FinishInput struct {
	LeaseGeneration int     `json:"lease_generation"`
	Success         bool    `json:"success"`
	InlineBody      *string `json:"inline_body,omitempty"`
	ArtifactURI     *string `json:"artifact_uri,omitempty"`
}

func (h *ExecutionsBrokerHandler) finish(w http.ResponseWriter, r *http.Request) {
	ctx := contextWithRequest(r.Context(), r)
	_, err := h.principal(ctx)
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req FinishInput
	if err := decodeJSON(w, r, &req, maxJSONBodyBytes); err != nil {
		writeError(w, r, err)
		return
	}
	in := consuming.FinishInput{ExecutionID: id, LeaseGeneration: req.LeaseGeneration, Result: consuming.FinishResult{Success: req.Success, InlineBody: req.InlineBody, ArtifactURI: req.ArtifactURI}}
	if err := h.consuming.Finish(ctx, in); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ExecutionsBrokerHandler) renew(w http.ResponseWriter, r *http.Request) {
	ctx := contextWithRequest(r.Context(), r)
	_, err := h.principal(ctx)
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req dto.RenewLeaseRequest
	if err := decodeJSON(w, r, &req, maxJSONBodyBytes); err != nil {
		writeError(w, r, err)
		return
	}
	exp, err := time.Parse(time.RFC3339, req.LeaseExpiresAt)
	if err != nil {
		writeError(w, r, fmt.Errorf("%w: invalid lease_expires_at", errInvalidBody))
		return
	}
	err = h.leasing.Renew(ctx, leasing.RenewInput{ExecutionID: id, LeaseGeneration: req.LeaseGeneration, NewExpiry: exp})
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func ackResultRef(v any) (inline, artifact *string) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, nil
		}
		s := string(b)
		return &s, nil
	}
	if a, _ := m["artifact_uri"].(string); strings.TrimSpace(a) != "" {
		return nil, &a
	}
	if ib, ok := m["inline_body"]; ok && ib != nil {
		switch x := ib.(type) {
		case string:
			if strings.TrimSpace(x) != "" {
				return &x, nil
			}
		default:
			b, err := json.Marshal(x)
			if err == nil {
				s := string(b)
				return &s, nil
			}
		}
	}
	return nil, nil
}

func (h *ExecutionsBrokerHandler) ack(w http.ResponseWriter, r *http.Request) {
	ctx := contextWithRequest(r.Context(), r)
	_, err := h.principal(ctx)
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req dto.AckRequest
	if err := decodeJSON(w, r, &req, maxJSONBodyBytes); err != nil {
		writeError(w, r, err)
		return
	}
	inline, artifact := ackResultRef(req.Result)
	err = h.consuming.Ack(ctx, consuming.AckInput{ExecutionID: id, LeaseGeneration: req.LeaseGeneration, Result: consuming.ResultRef{InlineBody: inline, ArtifactURI: artifact}})
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ExecutionsBrokerHandler) nack(w http.ResponseWriter, r *http.Request) {
	ctx := contextWithRequest(r.Context(), r)
	_, err := h.principal(ctx)
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req dto.NackRequest
	if err := decodeJSON(w, r, &req, maxJSONBodyBytes); err != nil {
		writeError(w, r, err)
		return
	}
	err = h.consuming.Nack(ctx, consuming.NackInput{ExecutionID: id, LeaseGeneration: req.LeaseGeneration, Error: consuming.ExecutionError{Code: req.ErrorCode, Message: req.ErrorMessage}, Retryable: req.Retryable})
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ExecutionsBrokerHandler) cancel(w http.ResponseWriter, r *http.Request) {
	ctx := contextWithRequest(r.Context(), r)
	_, err := h.auth.Resolve(ctx)
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	in := consuming.CancelInput{ExecutionID: id}
	if err := h.consuming.Cancel(ctx, in); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ExecutionsBrokerHandler) principal(ctx context.Context) (auth.Principal, error) {
	p, err := h.auth.Resolve(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	return p, nil
}
