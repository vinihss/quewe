package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	httpadapter "github.com/vinihss/quewe/services/quewe/internal/adapters/inbound/http"
	croncalc "github.com/vinihss/quewe/services/quewe/internal/adapters/outbound/cron"
	"github.com/vinihss/quewe/services/quewe/internal/adapters/outbound/memory"
	"github.com/vinihss/quewe/services/quewe/internal/adapters/outbound/postgres"
	appleasing "github.com/vinihss/quewe/services/quewe/internal/application/leasing"
	appscheduling "github.com/vinihss/quewe/services/quewe/internal/application/scheduling"
	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/clock"
	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/config"
	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/id"
)

func buildDependencies(ctx context.Context, cfg config.Config, log *slog.Logger) (Dependencies, func(), error) {
	deps := Dependencies{Config: cfg, Log: log, Clock: clock.System{}, IDs: id.Random{}}
	cleanup := func() {}
	if cfg.DBEnabled {
		pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			return Dependencies{}, cleanup, fmt.Errorf("pgxpool: %w", err)
		}
		cleanup = func() { pool.Close() }
		deps.Pool = pool
		deps.Tasks = postgres.NewTaskRepository(pool)
		deps.Executions = postgres.NewExecutionRepository(pool)
		deps.Queue = postgres.NewQueueRepository(pool)
		deps.Workers = postgres.NewWorkerRepository(pool)
		deps.Groups = postgres.NewGroupRepository(pool)
		deps.Schedules = postgres.NewScheduleRepository(pool)
		deps.CapabilitiesRepo = postgres.NewCapabilityRepository(pool)
		deps.Cron = croncalc.New()
		deps.Ready = func(ctx context.Context) error { return pool.Ping(ctx) }
		deps.Leasing = appleasing.NewService(deps.Queue, deps.Executions, deps.Clock)
		deps.Scheduler = appscheduling.New(appscheduling.Deps{
			Tasks:  deps.Tasks,
			Execs:  deps.Executions,
			Scheds: deps.Schedules,
			Queue:  deps.Queue,
			Calc:   deps.Cron,
			Tx:     postgres.NewTransactor(pool),
			Clock:  deps.Clock,
			IDGen:  deps.IDs,
		})
	} else {
		deps.Tasks = memory.NewTaskRepository()
		deps.Ready = func(context.Context) error { return nil }
	}
	if cfg.DBEnabled {
		bearer := httpadapter.NewBearerTokenAuthResolver(deps.Pool)
		if cfg.AllowDebugAuthStub() {
			// Em dev, aceita Bearer token (se enviado) e também X-Debug-Principal-Id.
			deps.Auth = httpadapter.NewChainAuthResolver(bearer, httpadapter.NewDebugStubAuthResolver())
			log.Warn("debug auth stub enabled (token auth also active)")
		} else {
			deps.Auth = bearer
		}
	} else if cfg.AllowDebugAuthStub() {
		deps.Auth = httpadapter.NewDebugStubAuthResolver()
		log.Warn("debug auth stub enabled")
	} else {
		deps.Auth = httpadapter.NewFailClosedAuthResolver()
	}
	return deps, cleanup, nil
}

func BuildDependencies(ctx context.Context, cfg config.Config, log *slog.Logger) (Dependencies, func(), error) {
	return buildDependencies(ctx, cfg, log)
}
