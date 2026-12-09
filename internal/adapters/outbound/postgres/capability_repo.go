package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vinihss/quewe/services/quewe/internal/domain/capability"
	"github.com/vinihss/quewe/services/quewe/internal/ports/repositories"
)

type CapabilityRepository struct{ pool *pgxpool.Pool }

func NewCapabilityRepository(pool *pgxpool.Pool) *CapabilityRepository {
	return &CapabilityRepository{pool: pool}
}

func (r *CapabilityRepository) Create(ctx context.Context, c capability.Capability) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO capabilities
	(id,name,description,category,builtin,enabled,version,executor_type,handler,contract_schema,params_schema,defaults,config_schema,allowed_overrides,created_at,updated_at)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		c.ID, c.Name, nullStr(c.Description), nullStr(c.Category), c.Builtin, c.Enabled, c.Version, c.ExecutorType, nullStr(c.Handler),
		nullJSON(c.ContractSchema), nullJSON(c.ParamsSchema), nullJSON(c.Defaults), nullJSON(c.ConfigSchema), nullJSON(c.AllowedOverrides),
		c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create capability: %w", err)
	}
	return nil
}

func (r *CapabilityRepository) Update(ctx context.Context, c capability.Capability) error {
	ct, err := r.pool.Exec(ctx, `UPDATE capabilities SET
	description=$2,category=$3,builtin=$4,enabled=$5,version=$6,executor_type=$7,handler=$8,
	contract_schema=$9,params_schema=$10,defaults=$11,config_schema=$12,allowed_overrides=$13,updated_at=$14
	WHERE name=$1`,
		c.Name, nullStr(c.Description), nullStr(c.Category), c.Builtin, c.Enabled, c.Version, c.ExecutorType, nullStr(c.Handler),
		nullJSON(c.ContractSchema), nullJSON(c.ParamsSchema), nullJSON(c.Defaults), nullJSON(c.ConfigSchema), nullJSON(c.AllowedOverrides), c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("update capability: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}
	return nil
}

func (r *CapabilityRepository) Delete(ctx context.Context, name string) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM capabilities WHERE name=$1 AND builtin=FALSE`, name)
	if err != nil {
		return fmt.Errorf("delete capability: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}
	return nil
}

func (r *CapabilityRepository) GetByName(ctx context.Context, name string) (capability.Capability, error) {
	row := r.pool.QueryRow(ctx, `SELECT id,name,description,category,builtin,enabled,version,executor_type,handler,contract_schema,params_schema,defaults,config_schema,allowed_overrides,created_at,updated_at
	FROM capabilities WHERE name=$1`, name)
	c, err := scanCapability(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return capability.Capability{}, repositories.ErrNotFound
	}
	return c, err
}

func (r *CapabilityRepository) List(ctx context.Context) ([]capability.Capability, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,name,description,category,builtin,enabled,version,executor_type,handler,contract_schema,params_schema,defaults,config_schema,allowed_overrides,created_at,updated_at
	FROM capabilities ORDER BY builtin DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []capability.Capability
	for rows.Next() {
		c, err := scanCapability(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CapabilityRepository) CatalogVersion(ctx context.Context) (string, error) {
	var v string
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(MAX(EXTRACT(EPOCH FROM updated_at)::bigint),0)::text || ':' || COUNT(*)::text || ':' || COALESCE(SUM(version),0)::text FROM capabilities`).Scan(&v)
	if err != nil {
		return "", fmt.Errorf("catalog version: %w", err)
	}
	return v, nil
}

func (r *CapabilityRepository) UpsertWorkerConfig(ctx context.Context, cfg capability.WorkerCapabilityConfig) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO worker_capability_configs
	(worker_id,capability_name,contract_version,enabled,params,overrides,synced_at,updated_at)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	ON CONFLICT (worker_id,capability_name) DO UPDATE SET
	contract_version=EXCLUDED.contract_version, enabled=EXCLUDED.enabled, params=EXCLUDED.params, overrides=EXCLUDED.overrides, synced_at=EXCLUDED.synced_at, updated_at=EXCLUDED.updated_at`,
		cfg.WorkerID, cfg.CapabilityName, cfg.ContractVersion, cfg.Enabled, nullJSON(cfg.Params), nullJSON(cfg.Overrides), cfg.SyncedAt, cfg.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert worker capability config: %w", err)
	}
	return nil
}

func (r *CapabilityRepository) GetWorkerConfigs(ctx context.Context, workerID string) ([]capability.WorkerCapabilityConfig, error) {
	rows, err := r.pool.Query(ctx, `SELECT worker_id,capability_name,contract_version,enabled,params,overrides,synced_at,updated_at
	FROM worker_capability_configs WHERE worker_id=$1 ORDER BY capability_name`, workerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []capability.WorkerCapabilityConfig
	for rows.Next() {
		cfg, err := scanWorkerConfig(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func (r *CapabilityRepository) GetWorkerConfig(ctx context.Context, workerID, capabilityName string) (capability.WorkerCapabilityConfig, error) {
	row := r.pool.QueryRow(ctx, `SELECT worker_id,capability_name,contract_version,enabled,params,overrides,synced_at,updated_at
	FROM worker_capability_configs WHERE worker_id=$1 AND capability_name=$2`, workerID, capabilityName)
	cfg, err := scanWorkerConfig(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return capability.WorkerCapabilityConfig{}, repositories.ErrNotFound
	}
	return cfg, err
}

func scanCapability(row pgx.Row) (capability.Capability, error) {
	var c capability.Capability
	var desc, cat, handler *string
	var contract, params, defaults, cfg, allowed []byte
	err := row.Scan(&c.ID, &c.Name, &desc, &cat, &c.Builtin, &c.Enabled, &c.Version, &c.ExecutorType, &handler,
		&contract, &params, &defaults, &cfg, &allowed, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return capability.Capability{}, err
	}
	if desc != nil { c.Description = *desc }
	if cat != nil { c.Category = *cat }
	if handler != nil { c.Handler = *handler }
	c.ContractSchema = toRaw(contract)
	c.ParamsSchema = toRaw(params)
	c.Defaults = toRaw(defaults)
	c.ConfigSchema = toRaw(cfg)
	c.AllowedOverrides = toRaw(allowed)
	return c, nil
}

func scanWorkerConfig(row pgx.Row) (capability.WorkerCapabilityConfig, error) {
	var c capability.WorkerCapabilityConfig
	var params, overrides []byte
	err := row.Scan(&c.WorkerID, &c.CapabilityName, &c.ContractVersion, &c.Enabled, &params, &overrides, &c.SyncedAt, &c.UpdatedAt)
	if err != nil {
		return capability.WorkerCapabilityConfig{}, err
	}
	c.Params = toRaw(params)
	c.Overrides = toRaw(overrides)
	return c, nil
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nullJSON(b json.RawMessage) []byte {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return []byte(b)
}

func toRaw(b []byte) json.RawMessage {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}

var _ repositories.CapabilityRepository = (*CapabilityRepository)(nil)
