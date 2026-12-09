package scheduling

import (
	"context"
	"fmt"
	"time"

	"github.com/vinihss/quewe/services/quewe/internal/domain/execution"
	"github.com/vinihss/quewe/services/quewe/internal/domain/queue"
	"github.com/vinihss/quewe/services/quewe/internal/domain/task"
	"github.com/vinihss/quewe/services/quewe/internal/ports/clock"
	"github.com/vinihss/quewe/services/quewe/internal/ports/id"
	"github.com/vinihss/quewe/services/quewe/internal/ports/repositories"
	"github.com/vinihss/quewe/services/quewe/internal/ports/schedule"
	"github.com/vinihss/quewe/services/quewe/internal/ports/tx"
)

const misfireWindow = 300 * time.Second

type Deps struct {
	Tasks  repositories.TaskRepository
	Execs  repositories.ExecutionRepository
	Scheds repositories.ScheduleRepository
	Queue  repositories.QueueRepository
	Calc   schedule.NextRunCalculator
	Tx     tx.Transactor
	Clock  clock.Clock
	IDGen  id.Generator
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) SchemaTick(ctx context.Context, now time.Time) error {
	due, err := s.d.Scheds.FindDue(ctx, now)
	if err != nil {
		return fmt.Errorf("find due: %w", err)
	}
	for _, tsk := range due {
		if err := s.processOne(ctx, tsk, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) enqueue(ctx context.Context, tsk task.Definition, exec execution.Execution, now time.Time) error {
	if s.d.Queue == nil {
		return nil
	}
	msg := queue.QueueMessage{
		ID:          s.d.IDGen.New(),
		ExecutionID: exec.ID,
		Queue:       "default",
		Capability:  tsk.Target.Capability,
		Priority:    tsk.ExecutionPolicy.Priority,
		AvailableAt: now,
		Status:      queue.StatusQueued,
		Attempts:    0,
		CreatedAt:   now,
	}
	if err := s.d.Queue.Enqueue(ctx, msg); err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}
	return nil
}

func (s *Service) createAndEnqueue(ctx context.Context, tsk task.Definition, scheduledFor, now time.Time) error {
	exec := execution.Execution{
		ID:           s.d.IDGen.New(),
		OwnerID:      tsk.OwnerID,
		TaskID:       tsk.ID,
		Status:       execution.StatusQueued,
		Attempt:      1,
		MaxAttempts:  tsk.ExecutionPolicy.MaxAttempts(),
		ScheduledFor: scheduledFor,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.d.Execs.Create(ctx, exec); err != nil {
		if err == repositories.ErrConflict {
			return nil
		}
		return fmt.Errorf("create execution: %w", err)
	}
	return s.enqueue(ctx, tsk, exec, now)
}

func (s *Service) processOne(ctx context.Context, tsk task.Definition, now time.Time) error {
	return s.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		sched, err := s.d.Scheds.GetSchedule(ctx, tsk.ID)
		if err != nil {
			return err
		}
		if sched.NextRunAt == nil {
			return nil
		}
		nextRun := *sched.NextRunAt

		// once: fire once, advance to nil.
		if sched.Type == task.ScheduleOnce {
			if err := s.createAndEnqueue(ctx, tsk, nextRun, now); err != nil {
				return err
			}
			lr := now
			return s.d.Scheds.AdvanceSchedule(ctx, tsk.ID, &lr, nil)
		}

		// misfire handling (cron)
		late := now.Sub(nextRun) > misfireWindow
		if late && sched.MisfirePolicy == task.MisfireSkip {
			nr, err := s.d.Calc.NextRun(ctx, sched.Expression, sched.Timezone, now)
			if err != nil {
				return err
			}
			lr := now
			return s.d.Scheds.AdvanceSchedule(ctx, tsk.ID, &lr, &nr)
		}
		if late && sched.MisfirePolicy == task.MisfireRunOnce {
			if err := s.createAndEnqueue(ctx, tsk, nextRun, now); err != nil {
				return err
			}
		}

		// create execution for current due slot
		if err := s.createAndEnqueue(ctx, tsk, nextRun, now); err != nil {
			return err
		}

		// advance schedule
		nr, err := s.d.Calc.NextRun(ctx, sched.Expression, sched.Timezone, now)
		if err != nil {
			return err
		}
		lr := now
		return s.d.Scheds.AdvanceSchedule(ctx, tsk.ID, &lr, &nr)
	})
}
