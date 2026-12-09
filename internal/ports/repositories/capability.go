package repositories

import (
	"context"

	"github.com/vinihss/quewe/services/quewe/internal/domain/capability"
)

type CapabilityRepository interface {
	Create(ctx context.Context, c capability.Capability) error
	Update(ctx context.Context, c capability.Capability) error
	Delete(ctx context.Context, name string) error
	GetByName(ctx context.Context, name string) (capability.Capability, error)
	List(ctx context.Context) ([]capability.Capability, error)
	CatalogVersion(ctx context.Context) (string, error)
	UpsertWorkerConfig(ctx context.Context, cfg capability.WorkerCapabilityConfig) error
	GetWorkerConfigs(ctx context.Context, workerID string) ([]capability.WorkerCapabilityConfig, error)
	GetWorkerConfig(ctx context.Context, workerID, capabilityName string) (capability.WorkerCapabilityConfig, error)
}
