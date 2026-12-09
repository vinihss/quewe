package consuming

import (
	"context"
	"time"

	"github.com/vinihss/quewe/services/quewe/internal/application/apperr"
	"github.com/vinihss/quewe/services/quewe/internal/domain/execution"
	"github.com/vinihss/quewe/services/quewe/internal/domain/queue"
	"github.com/vinihss/quewe/services/quewe/internal/domain/task"
	portclock "github.com/vinihss/quewe/services/quewe/internal/ports/clock"
	"github.com/vinihss/quewe/services/quewe/internal/ports/repositories"
)

type Service struct {
	queue repositories.QueueRepository
	exec  repositories.ExecutionRepository
	tasks repositories.TaskRepository
	clock portclock.Clock
}

func NewService(q repositories.QueueRepository, e repositories.ExecutionRepository, t repositories.TaskRepository, c portclock.Clock) *Service {
	return &Service{queue: q, exec: e, tasks: t, clock: c}
}

type QueueMessageEnvelope struct {
	MessageID       string
	ExecutionID     string
	TaskID          string
	Type            string
	Capability      string
	Attempt         int
	MaxAttempts     int
	LeaseGeneration int
	LeaseExpiresAt  time.Time
	TimeoutSeconds  int
	IdempotencyKey  string
	Payload         []byte
	TraceContext    map[string]string
}

type ConsumeInput struct {
	WorkerID     string
	Capabilities []string
	Max          int
	Wait         time.Duration
}

type ConsumeOutput struct {
	Messages []QueueMessageEnvelope
}

func (s *Service) Consume(ctx context.Context, in ConsumeInput) (ConsumeOutput, error) {
	if in.Max <= 0 {
		in.Max = 1
	}
	msgs, err := s.queue.Reserve(ctx, in.WorkerID, in.Capabilities, in.Max)
	if err != nil {
		return ConsumeOutput{}, apperr.Wrap(apperr.CodeInternal, "reserve", err)
	}
	if len(msgs) == 0 && in.Wait > 0 {
		select {
		case <-time.After(in.Wait):
		case <-ctx.Done():
			return ConsumeOutput{}, ctx.Err()
		}
		msgs, err = s.queue.Reserve(ctx, in.WorkerID, in.Capabilities, in.Max)
		if err != nil {
			return ConsumeOutput{}, apperr.Wrap(apperr.CodeInternal, "reserve", err)
		}
	}
	out := ConsumeOutput{}
	for _, m := range msgs {
		ex, err := s.exec.GetByExecutionID(ctx, m.ExecutionID)
		if err != nil {
			return ConsumeOutput{}, apperr.Wrap(apperr.CodeNotFound, "execution", err)
		}
		// Mark execution as running for the reserved lease.
		if ex.Status == execution.StatusQueued || ex.Status == execution.StatusRetrying {
			_ = s.exec.UpdateStatus(ctx, m.ExecutionID, execution.StatusRunning, ex.Status)
			_ = s.exec.SetWorker(ctx, m.ExecutionID, in.WorkerID, m.Attempts, m.LeaseGeneration)
		}
		tdef, err := s.tasks.GetByTaskID(ctx, ex.TaskID)
		if err != nil {
			return ConsumeOutput{}, apperr.Wrap(apperr.CodeNotFound, "task", err)
		}
		leaseExp := time.Time{}
		if m.LeaseExpiresAt != nil {
			leaseExp = *m.LeaseExpiresAt
		}
		env := QueueMessageEnvelope{
			MessageID:       m.ID,
			ExecutionID:     m.ExecutionID,
			TaskID:          ex.TaskID,
			Type:            tdef.Type,
			Capability:      m.Capability,
			Attempt:         m.Attempts,
			MaxAttempts:     ex.MaxAttempts,
			LeaseGeneration: m.LeaseGeneration,
			LeaseExpiresAt:  leaseExp,
			TimeoutSeconds:  tdef.ExecutionPolicy.TimeoutSeconds,
			Payload:         tdef.Payload,
			TraceContext:    m.TraceContext,
		}
		out.Messages = append(out.Messages, env)
	}
	return out, nil
}

type AckInput struct {
	ExecutionID     string
	LeaseGeneration int
	Result          ResultRef
}

type ResultRef struct {
	InlineBody  *string
	ArtifactURI *string
}

func resultRef(inline, artifact *string) *string {
	if artifact != nil && *artifact != "" {
		return artifact
	}
	if inline != nil && *inline != "" {
		return inline
	}
	return nil
}

func (s *Service) Ack(ctx context.Context, in AckInput) error {
	ex, err := s.exec.GetByExecutionID(ctx, in.ExecutionID)
	if err != nil {
		return apperr.Wrap(apperr.CodeNotFound, "execution", err)
	}
	if ex.Status == execution.StatusCompleted || ex.Status == execution.StatusFailed || ex.Status == execution.StatusCancelled {
		return nil
	}
	ref := resultRef(in.Result.InlineBody, in.Result.ArtifactURI)
	if err := s.exec.SetResult(ctx, in.ExecutionID, ref, nil, nil); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "set result", err)
	}
	if err := s.queue.Ack(ctx, in.ExecutionID, in.LeaseGeneration); err != nil {
		return apperr.Wrap(apperr.CodeLeaseExpired, "ack lease", err)
	}
	if err := s.exec.UpdateStatus(ctx, in.ExecutionID, execution.StatusCompleted, execution.StatusRunning); err != nil {
		return apperr.Wrap(apperr.CodeInvalidTransition, "ack status", err)
	}
	return nil
}

type FinishResult struct {
	InlineBody   *string
	ArtifactURI  *string
	Success      bool
	ErrorCode    *string
	ErrorMessage *string
}

type FinishInput struct {
	ExecutionID     string
	LeaseGeneration int
	Result          FinishResult
}

func (s *Service) Finish(ctx context.Context, in FinishInput) error {
	ex, err := s.exec.GetByExecutionID(ctx, in.ExecutionID)
	if err != nil {
		return apperr.Wrap(apperr.CodeNotFound, "execution", err)
	}
	if ex.Status == execution.StatusCompleted || ex.Status == execution.StatusFailed || ex.Status == execution.StatusCancelled {
		return nil
	}
	ref := resultRef(in.Result.InlineBody, in.Result.ArtifactURI)
	if !in.Result.Success {
		if err := s.exec.SetResult(ctx, in.ExecutionID, ref, in.Result.ErrorCode, in.Result.ErrorMessage); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "set result", err)
		}
		if err := s.queue.Ack(ctx, in.ExecutionID, in.LeaseGeneration); err != nil {
			return apperr.Wrap(apperr.CodeLeaseExpired, "finish lease", err)
		}
		if err := s.exec.UpdateStatus(ctx, in.ExecutionID, execution.StatusFailed, execution.StatusRunning); err != nil {
			return apperr.Wrap(apperr.CodeInvalidTransition, "finish status", err)
		}
		return nil
	}
	if err := s.exec.SetResult(ctx, in.ExecutionID, ref, nil, nil); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "set result", err)
	}
	if err := s.queue.Ack(ctx, in.ExecutionID, in.LeaseGeneration); err != nil {
		return apperr.Wrap(apperr.CodeLeaseExpired, "finish lease", err)
	}
	if err := s.exec.UpdateStatus(ctx, in.ExecutionID, execution.StatusCompleted, execution.StatusRunning); err != nil {
		return apperr.Wrap(apperr.CodeInvalidTransition, "finish status", err)
	}
	return nil
}

type ExecutionError struct {
	Code    string
	Message string
}

type NackInput struct {
	ExecutionID     string
	LeaseGeneration int
	Error           ExecutionError
	Retryable       bool
}

func (s *Service) Nack(ctx context.Context, in NackInput) error {
	ex, err := s.exec.GetByExecutionID(ctx, in.ExecutionID)
	if err != nil {
		return apperr.Wrap(apperr.CodeNotFound, "execution", err)
	}
	if ex.Status == execution.StatusCompleted || ex.Status == execution.StatusFailed || ex.Status == execution.StatusCancelled || ex.Status == execution.StatusDeadLetter {
		return nil
	}
	if in.Retryable && ex.Attempt < ex.MaxAttempts {
		if in.Error.Code != "" || in.Error.Message != "" {
			code, msg := in.Error.Code, in.Error.Message
			_ = s.exec.SetResult(ctx, in.ExecutionID, nil, &code, &msg)
		}
		_ = s.exec.UpdateStatus(ctx, in.ExecutionID, execution.StatusRetrying, execution.StatusRunning)
		if err := s.queue.Nack(ctx, in.ExecutionID, in.LeaseGeneration); err != nil {
			return apperr.Wrap(apperr.CodeLeaseExpired, "nack lease", err)
		}
		return nil
	}
	// terminal failure: persist error and complete queue message (do not requeue)
	if in.Error.Code != "" || in.Error.Message != "" {
		code, msg := in.Error.Code, in.Error.Message
		_ = s.exec.SetResult(ctx, in.ExecutionID, nil, &code, &msg)
	}
	if err := s.queue.Ack(ctx, in.ExecutionID, in.LeaseGeneration); err != nil {
		return apperr.Wrap(apperr.CodeLeaseExpired, "nack terminal lease", err)
	}
	if err := s.exec.UpdateStatus(ctx, in.ExecutionID, execution.StatusFailed, execution.StatusRunning); err != nil {
		return apperr.Wrap(apperr.CodeInvalidTransition, "nack terminal status", err)
	}
	return nil
}

type CancelInput struct {
	ExecutionID string
}

func (s *Service) Cancel(ctx context.Context, in CancelInput) error {
	ex, err := s.exec.GetByExecutionID(ctx, in.ExecutionID)
	if err != nil {
		return apperr.Wrap(apperr.CodeNotFound, "execution", err)
	}
	if ex.Status == execution.StatusPending || ex.Status == execution.StatusQueued {
		if err := s.exec.UpdateStatus(ctx, in.ExecutionID, execution.StatusCancelled, ex.Status); err != nil {
			return apperr.Wrap(apperr.CodeInvalidTransition, "cancel", err)
		}
		_ = s.queue.Release(ctx, in.ExecutionID, 0)
		return nil
	}
	if ex.Status == execution.StatusRunning {
		now := s.clock.Now()
		if err := s.exec.RequestCancel(ctx, in.ExecutionID, now); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "request cancel", err)
		}
		return nil
	}
	return apperr.New(apperr.CodeInvalidTransition, "cannot cancel")
}

var _ = task.Definition{}
var _ = queue.QueueMessage{}
