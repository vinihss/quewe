package capabilities

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/vinihss/quewe/services/quewe/internal/application/apperr"
	domain "github.com/vinihss/quewe/services/quewe/internal/domain/capability"
	portclock "github.com/vinihss/quewe/services/quewe/internal/ports/clock"
	portid "github.com/vinihss/quewe/services/quewe/internal/ports/id"
	"github.com/vinihss/quewe/services/quewe/internal/ports/repositories"
)

type Service struct {
	repo  repositories.CapabilityRepository
	clock portclock.Clock
	ids   portid.Generator
}

func NewService(repo repositories.CapabilityRepository, clock portclock.Clock, ids portid.Generator) *Service {
	return &Service{repo: repo, clock: clock, ids: ids}
}

type CreateInput struct {
	Name             string
	Description      string
	Category         string
	ExecutorType     string
	Handler          string
	ContractSchema   json.RawMessage
	ParamsSchema     json.RawMessage
	Defaults         json.RawMessage
	ConfigSchema     json.RawMessage
	AllowedOverrides json.RawMessage
	Enabled          *bool
}

func (s *Service) Create(ctx context.Context, in CreateInput) (domain.Capability, error) {
	if !domain.ValidName(in.Name) {
		return domain.Capability{}, apperr.Validatestion("invalid capability name")
	}
	if in.ExecutorType == "" {
		in.ExecutorType = "template"
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := s.clock.Now()
	c := domain.Capability{
		ID:               s.ids.New(),
		Name:             in.Name,
		Description:      in.Description,
		Category:         in.Category,
		Builtin:          false,
		Enabled:          enabled,
		Version:          1,
		ExecutorType:     in.ExecutorType,
		Handler:          in.Handler,
		ContractSchema:   in.ContractSchema,
		ParamsSchema:     in.ParamsSchema,
		Defaults:         in.Defaults,
		ConfigSchema:     in.ConfigSchema,
		AllowedOverrides: in.AllowedOverrides,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.repo.Create(ctx, c); err != nil {
		return domain.Capability{}, apperr.Wrap(apperr.CodeInternal, "create capability", err)
	}
	return c, nil
}

type UpdateInput struct {
	Name             string
	Description      *string
	Category         *string
	Enabled          *bool
	Handler          *string
	ContractSchema   json.RawMessage
	ParamsSchema     json.RawMessage
	Defaults         json.RawMessage
	ConfigSchema     json.RawMessage
	AllowedOverrides json.RawMessage
}

func (s *Service) Update(ctx context.Context, in UpdateInput) (domain.Capability, error) {
	cur, err := s.repo.GetByName(ctx, in.Name)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) || errors.Is(err, domain.ErrNotFound) {
			return domain.Capability{}, apperr.Wrap(apperr.CodeNotFound, "capability", err)
		}
		return domain.Capability{}, apperr.Wrap(apperr.CodeInternal, "get capability", err)
	}
	if in.Description != nil {
		cur.Description = *in.Description
	}
	if in.Category != nil {
		cur.Category = *in.Category
	}
	if in.Enabled != nil {
		cur.Enabled = *in.Enabled
	}
	if in.Handler != nil {
		cur.Handler = *in.Handler
	}
	if len(in.ContractSchema) > 0 {
		cur.ContractSchema = in.ContractSchema
	}
	if len(in.ParamsSchema) > 0 {
		cur.ParamsSchema = in.ParamsSchema
	}
	if len(in.Defaults) > 0 {
		cur.Defaults = in.Defaults
	}
	if len(in.ConfigSchema) > 0 {
		cur.ConfigSchema = in.ConfigSchema
	}
	if len(in.AllowedOverrides) > 0 {
		cur.AllowedOverrides = in.AllowedOverrides
	}
	cur.Version++
	cur.UpdatedAt = s.clock.Now()
	if err := s.repo.Update(ctx, cur); err != nil {
		return domain.Capability{}, apperr.Wrap(apperr.CodeInternal, "update capability", err)
	}
	return cur, nil
}

func (s *Service) Delete(ctx context.Context, name string) error {
	if err := s.repo.Delete(ctx, name); err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return apperr.Wrap(apperr.CodeNotFound, "capability", err)
		}
		return apperr.Wrap(apperr.CodeInternal, "delete capability", err)
	}
	return nil
}

func (s *Service) Get(ctx context.Context, name string) (domain.Capability, error) {
	c, err := s.repo.GetByName(ctx, name)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return domain.Capability{}, apperr.Wrap(apperr.CodeNotFound, "capability", err)
		}
		return domain.Capability{}, apperr.Wrap(apperr.CodeInternal, "get capability", err)
	}
	return c, nil
}

func (s *Service) List(ctx context.Context) ([]domain.Capability, error) {
	cs, err := s.repo.List(ctx)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list capabilities", err)
	}
	return cs, nil
}

func (s *Service) CatalogVersion(ctx context.Context) (string, error) {
	v, err := s.repo.CatalogVersion(ctx)
	if err != nil {
		return "", apperr.Wrap(apperr.CodeInternal, "catalog version", err)
	}
	return v, nil
}

type SyncInput struct {
	WorkerID     string
	Capabilities []string
}

type SyncOutput struct {
	Capabilities []domain.SyncResult `json:"capabilities"`
}

func (s *Service) Sync(ctx context.Context, in SyncInput) (SyncOutput, error) {
	out := SyncOutput{Capabilities: []domain.SyncResult{}}
	now := s.clock.Now()
	for _, name := range in.Capabilities {
		c, err := s.repo.GetByName(ctx, name)
		if err != nil {
			continue
		}
		if !c.Enabled {
			continue
		}
		cfg, err := s.repo.GetWorkerConfig(ctx, in.WorkerID, name)
		if err != nil {
			cfg = domain.WorkerCapabilityConfig{WorkerID: in.WorkerID, CapabilityName: name, ContractVersion: c.Version, Enabled: true, SyncedAt: now, UpdatedAt: now}
		} else {
			cfg.ContractVersion = c.Version
			cfg.SyncedAt = now
			cfg.UpdatedAt = now
		}
		_ = s.repo.UpsertWorkerConfig(ctx, cfg)
		out.Capabilities = append(out.Capabilities, domain.SyncResult{
			Name:             c.Name,
			Version:          c.Version,
			Description:      c.Description,
			Category:         c.Category,
			ExecutorType:     c.ExecutorType,
			Handler:          c.Handler,
			Enabled:          c.Enabled,
			ContractSchema:   c.ContractSchema,
			ParamsSchema:     c.ParamsSchema,
			Defaults:         c.Defaults,
			ConfigSchema:     c.ConfigSchema,
			AllowedOverrides: c.AllowedOverrides,
			Params:           cfg.Params,
			Overrides:        cfg.Overrides,
		})
	}
	return out, nil
}

func (s *Service) WorkerConfigs(ctx context.Context, workerID string) ([]domain.WorkerCapabilityConfig, error) {
	cfgs, err := s.repo.GetWorkerConfigs(ctx, workerID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list worker capability configs", err)
	}
	return cfgs, nil
}
