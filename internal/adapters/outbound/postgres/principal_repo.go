package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/id"
	"github.com/vinihss/quewe/services/quewe/internal/ports/auth"
	"github.com/vinihss/quewe/services/quewe/internal/ports/repositories"
)

// PrincipalRepository persists principals and resolves bearer tokens.
type PrincipalRepository struct{ pool *pgxpool.Pool }

func NewPrincipalRepository(pool *pgxpool.Pool) *PrincipalRepository {
	return &PrincipalRepository{pool: pool}
}

func (r *PrincipalRepository) ResolveByTokenHash(ctx context.Context, hash string) (auth.Principal, error) {
	var p auth.Principal
	var active bool
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, kind, active FROM principals WHERE token_hash=$1`, hash).
		Scan(&p.ID, &p.Kind, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, repositories.ErrNotFound
	}
	if err != nil {
		return auth.Principal{}, fmt.Errorf("resolve token: %w", err)
	}
	if !active {
		return auth.Principal{}, repositories.ErrNotFound
	}
	return p, nil
}

func (r *PrincipalRepository) EnsureToken(ctx context.Context, principalID, name, kind, tokenHash string) (string, error) {
	if kind == "" {
		kind = "worker"
	}
	if name == "" {
		name = principalID
	}
	var idOut string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO principals (id, kind, name, token_hash, active)
		VALUES ($1::uuid, $2, $3, $4, true)
		ON CONFLICT (id) DO UPDATE SET token_hash=EXCLUDED.token_hash, kind=EXCLUDED.kind, name=EXCLUDED.name, active=true, updated_at=now()
		RETURNING id::text
	`, id.ToUUID(principalID), kind, name, tokenHash).Scan(&idOut)
	if err != nil {
		return "", fmt.Errorf("ensure principal token: %w", err)
	}
	return idOut, nil
}

var _ auth.Store = (*PrincipalRepository)(nil)
