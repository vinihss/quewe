package app

import (
	"net/http"

	httpadapter "github.com/vinihss/quewe/services/quewe/internal/adapters/inbound/http"
	appcaps "github.com/vinihss/quewe/services/quewe/internal/application/capabilities"
)

func registerCapabilitiesFeature(api *http.ServeMux, deps Dependencies) error {
	if deps.CapabilitiesRepo == nil || deps.Auth == nil {
		return nil
	}
	svc := appcaps.NewService(deps.CapabilitiesRepo, deps.Clock, deps.IDs)
	h := httpadapter.NewCapabilitiesHandler(svc, deps.Auth)
	h.Register(api)
	return nil
}
