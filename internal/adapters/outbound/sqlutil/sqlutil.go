// Package sqlutil contains small helpers shared by the database adapters.
//
// It keeps driver-specific concerns (context-carried transactions, error
// translation) out of the repositories' public code.
package sqlutil

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/vinihss/quewe/services/quewe/internal/ports/repositories"
)

// Executor is the subset of *sql.DB, *sql.Tx and *sql.Conn used by the
// repositories. Carrying an Executor in the context lets a Transactor run
// multiple repository calls in the same transaction without leaking *sql.Tx
// through every port signature.
type Executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type executorKey struct{}

// WithExecutor returns a context that routes repository calls through e.
func WithExecutor(ctx context.Context, e Executor) context.Context {
	return context.WithValue(ctx, executorKey{}, e)
}

// ExecutorFrom returns the executor stored in ctx, or fallback when absent.
func ExecutorFrom(ctx context.Context, fallback Executor) Executor {
	if e, ok := ctx.Value(executorKey{}).(Executor); ok && e != nil {
		return e
	}
	return fallback
}

// MapError translates driver errors into the repository sentinels.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return repositories.ErrNotFound
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unique constraint failed") || strings.Contains(msg, "unique constraint") {
		return repositories.ErrConflict
	}
	return err
}
