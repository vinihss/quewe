package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/vinihss/quewe/services/quewe/internal/adapters/outbound/sqlutil"
	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/id"
	"github.com/vinihss/quewe/services/quewe/internal/ports/auth"
)

// PrincipalRepository persists principals and resolves bearer tokens.
type PrincipalRepository struct{ db *DB }

func NewPrincipalRepository(db *DB) *PrincipalRepository {
	return &PrincipalRepository{db: db}
}

func (r *PrincipalRepository) ResolveByTokenHash(ctx context.Context, hash string) (auth.Principal, error) {
	row := sqlutil.ExecutorFrom(ctx, r.db).QueryRowContext(ctx,
		`SELECT id, kind FROM principals WHERE token_hash=? AND active=1`, hash)
	var p auth.Principal
	if err := row.Scan(&p.ID, &p.Kind); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return auth.Principal{}, sqlutil.MapError(err)
		}
		return auth.Principal{}, fmt.Errorf("resolve token: %w", err)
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
	principalUUID := id.ToUUID(principalID)
	_, err := sqlutil.ExecutorFrom(ctx, r.db).ExecContext(ctx, `
		INSERT INTO principals (id, kind, name, token_hash, active, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (id) DO UPDATE SET token_hash=excluded.token_hash, kind=excluded.kind, name=excluded.name, active=1, updated_at=CURRENT_TIMESTAMP
	`, principalUUID, kind, name, tokenHash)
	if err != nil {
		return "", fmt.Errorf("ensure principal token: %w", err)
	}
	return principalUUID, nil
}

var _ auth.Store = (*PrincipalRepository)(nil)
