package http

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vinihss/quewe/services/quewe/internal/application/consuming"
	"github.com/vinihss/quewe/services/quewe/internal/application/leasing"
	apptasks "github.com/vinihss/quewe/services/quewe/internal/application/tasks"
	"github.com/vinihss/quewe/services/quewe/internal/application/workers"
	"github.com/vinihss/quewe/services/quewe/internal/domain/execution"
	"github.com/vinihss/quewe/services/quewe/internal/domain/queue"
	"github.com/vinihss/quewe/services/quewe/internal/domain/task"
	workerdom "github.com/vinihss/quewe/services/quewe/internal/domain/worker"
	"github.com/vinihss/quewe/services/quewe/internal/ports/repositories"
)

type brokerClock struct{ t time.Time }

func (c brokerClock) Now() time.Time { return c.t }

type fakeTaskRepo struct{ items []task.Definition }

func (r *fakeTaskRepo) Create(_ context.Context, def task.Definition) error {
	r.items = append(r.items, def)
	return nil
}
func (r *fakeTaskRepo) GetByID(_ context.Context, ownerID, id string) (task.Definition, error) {
	for _, it := range r.items {
		if it.ID == id && it.OwnerID == ownerID {
			return it, nil
		}
	}
	return task.Definition{}, repositories.ErrNotFound
}
func (r *fakeTaskRepo) GetByTaskID(_ context.Context, taskID string) (task.Definition, error) {
	for _, it := range r.items {
		if it.ID == taskID {
			return it, nil
		}
	}
	return task.Definition{}, repositories.ErrNotFound
}
func (r *fakeTaskRepo) List(_ context.Context, f repositories.TaskListFilter) (repositories.TaskPage, error) {
	var out []task.Definition
	for _, it := range r.items {
		if it.OwnerID != f.OwnerID {
			continue
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return repositories.TaskPage{Items: out}, nil
}

type fakeExecRepo struct {
	items map[string]execution.Execution
}

func newFakeExecRepo() *fakeExecRepo { return &fakeExecRepo{items: map[string]execution.Execution{}} }

func (r *fakeExecRepo) Create(_ context.Context, exec execution.Execution) error {
	r.items[exec.ID] = exec
	return nil
}
func (r *fakeExecRepo) GetByID(_ context.Context, _, executionID string) (execution.Execution, error) {
	e, ok := r.items[executionID]
	if !ok {
		return execution.Execution{}, repositories.ErrNotFound
	}
	return e, nil
}
func (r *fakeExecRepo) GetByExecutionID(_ context.Context, executionID string) (execution.Execution, error) {
	return r.GetByID(context.Background(), "", executionID)
}
func (r *fakeExecRepo) List(_ context.Context, _ repositories.ExecutionListFilter) (repositories.ExecutionPage, error) {
	return repositories.ExecutionPage{}, nil
}
func (r *fakeExecRepo) UpdateStatus(_ context.Context, executionID string, status execution.Status, expectedStatus execution.Status) error {
	e, ok := r.items[executionID]
	if !ok {
		return repositories.ErrNotFound
	}
	if e.Status != expectedStatus {
		return fmt.Errorf("status mismatch: have %s want %s", e.Status, expectedStatus)
	}
	e.Status = status
	e.UpdatedAt = time.Now().UTC()
	r.items[executionID] = e
	return nil
}
func (r *fakeExecRepo) SetResult(_ context.Context, executionID string, resultRef *string, errorCode, errorMessage *string) error {
	e, ok := r.items[executionID]
	if !ok {
		return repositories.ErrNotFound
	}
	e.ResultRef = resultRef
	e.ErrorCode = errorCode
	e.ErrorMessage = errorMessage
	r.items[executionID] = e
	return nil
}
func (r *fakeExecRepo) SetWorker(_ context.Context, executionID, workerID string, attempt int, _ int) error {
	e, ok := r.items[executionID]
	if !ok {
		return repositories.ErrNotFound
	}
	e.WorkerID = &workerID
	e.Attempt = attempt
	r.items[executionID] = e
	return nil
}
func (r *fakeExecRepo) RequestCancel(_ context.Context, executionID string, requestedAt time.Time) error {
	e, ok := r.items[executionID]
	if !ok {
		return repositories.ErrNotFound
	}
	if e.Status == execution.StatusRunning && e.CancelRequestedAt == nil {
		t := requestedAt
		e.CancelRequestedAt = &t
		r.items[executionID] = e
	}
	return nil
}
func (r *fakeExecRepo) ListRunningCancelRequestedByWorker(_ context.Context, workerID string) ([]string, error) {
	var ids []string
	for _, e := range r.items {
		if e.WorkerID != nil && *e.WorkerID == workerID && e.Status == execution.StatusRunning && e.CancelRequestedAt != nil {
			ids = append(ids, e.ID)
		}
	}
	sort.Strings(ids)
	return ids, nil
}
func (r *fakeExecRepo) SetRedriveCount(_ context.Context, executionID string, count int) error {
	e := r.items[executionID]
	e.RedriveCount = count
	r.items[executionID] = e
	return nil
}
func (r *fakeExecRepo) GetRedriveCount(_ context.Context, executionID string) (int, error) {
	return r.items[executionID].RedriveCount, nil
}
func (r *fakeExecRepo) EnqueueRequeue(_ context.Context, _ string, _ time.Time) error { return nil }

type fakeQueueRepo struct {
	msgs  map[string]queue.QueueMessage
	acked map[string]bool
}

func newFakeQueueRepo() *fakeQueueRepo {
	return &fakeQueueRepo{msgs: map[string]queue.QueueMessage{}, acked: map[string]bool{}}
}
func (r *fakeQueueRepo) Enqueue(_ context.Context, msg queue.QueueMessage) error {
	r.msgs[msg.ExecutionID] = msg
	return nil
}
func (r *fakeQueueRepo) Reserve(_ context.Context, workerID string, _ []string, max int) ([]queue.QueueMessage, error) {
	var out []queue.QueueMessage
	for id, m := range r.msgs {
		if m.Status != queue.StatusQueued || len(out) >= max {
			continue
		}
		m.Status = queue.StatusReserved
		m.ReservedBy = &workerID
		m.LeaseGeneration++
		exp := time.Now().UTC().Add(time.Minute)
		m.LeaseExpiresAt = &exp
		m.Attempts++
		r.msgs[id] = m
		out = append(out, m)
	}
	return out, nil
}
func (r *fakeQueueRepo) RenewLease(_ context.Context, executionID string, gen int, newExpiry time.Time) error {
	m, ok := r.msgs[executionID]
	if !ok || m.Status != queue.StatusReserved || m.LeaseGeneration != gen {
		return repositories.ErrNotFound
	}
	m.LeaseExpiresAt = &newExpiry
	r.msgs[executionID] = m
	return nil
}
func (r *fakeQueueRepo) Ack(_ context.Context, executionID string, gen int) error {
	m, ok := r.msgs[executionID]
	if !ok || m.LeaseGeneration != gen {
		return repositories.ErrNotFound
	}
	r.acked[executionID] = true
	delete(r.msgs, executionID)
	return nil
}
func (r *fakeQueueRepo) Nack(_ context.Context, executionID string, gen int) error {
	m, ok := r.msgs[executionID]
	if !ok || m.LeaseGeneration != gen {
		return repositories.ErrNotFound
	}
	delete(r.msgs, executionID)
	return nil
}
func (r *fakeQueueRepo) ReapExpired(_ context.Context, _ time.Time) ([]queue.QueueMessage, error) {
	return nil, nil
}
func (r *fakeQueueRepo) Release(_ context.Context, executionID string, _ int) error {
	delete(r.msgs, executionID)
	return nil
}
func (r *fakeQueueRepo) GetByExecution(_ context.Context, executionID string) (queue.QueueMessage, error) {
	m, ok := r.msgs[executionID]
	if !ok {
		return queue.QueueMessage{}, repositories.ErrNotFound
	}
	return m, nil
}

type fakeWorkerRepo struct{ items map[string]workerdom.Worker }

func newFakeWorkerRepo() *fakeWorkerRepo {
	return &fakeWorkerRepo{items: map[string]workerdom.Worker{}}
}
func (r *fakeWorkerRepo) Register(_ context.Context, w workerdom.Worker, caps []string) error {
	w.Capabilities = caps
	r.items[w.WorkerID] = w
	return nil
}
func (r *fakeWorkerRepo) Heartbeat(_ context.Context, workerID string, now time.Time, _ map[string]any) error {
	w, ok := r.items[workerID]
	if !ok {
		return repositories.ErrNotFound
	}
	w.LastHeartbeatAt = now
	r.items[workerID] = w
	return nil
}
func (r *fakeWorkerRepo) Get(_ context.Context, workerID string) (workerdom.Worker, error) {
	w, ok := r.items[workerID]
	if !ok {
		return workerdom.Worker{}, repositories.ErrNotFound
	}
	return w, nil
}
func (r *fakeWorkerRepo) List(_ context.Context) ([]workerdom.Worker, error) { return nil, nil }
func (r *fakeWorkerRepo) SetStatus(_ context.Context, workerID string, status workerdom.Status) error {
	w := r.items[workerID]
	w.Status = status
	r.items[workerID] = w
	return nil
}

func brokerTestServer(t *testing.T) (nethttp.Handler, *fakeExecRepo, *fakeQueueRepo, *fakeTaskRepo, *fakeWorkerRepo) {
	t.Helper()
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	clk := brokerClock{t: now}
	execRepo := newFakeExecRepo()
	queueRepo := newFakeQueueRepo()
	taskRepo := &fakeTaskRepo{}
	workerRepo := newFakeWorkerRepo()
	consumeSvc := consuming.NewService(queueRepo, execRepo, taskRepo, clk)
	leaseSvc := leasing.NewService(queueRepo, execRepo, clk)
	workerSvc := workers.NewService(workerRepo, execRepo, clk)
	auth := NewDebugStubAuthResolver()
	bh := NewExecutionsBrokerHandler(consumeSvc, leaseSvc, auth)
	wh := NewWorkersHandler(workerSvc, consumeSvc, auth)
	api := nethttp.NewServeMux()
	bh.Register(api)
	wh.Register(api)
	// tasks handler not needed; mount for consistent behavior
	_ = apptasks.NewService(taskRepo, clk, &fixedIDs{next: []string{"x"}}, nil)
	return Mount(api, func(context.Context) error { return nil }), execRepo, queueRepo, taskRepo, workerRepo
}

func TestBrokerFinishPersistsResult(t *testing.T) {
	h, execRepo, queueRepo, _, _ := brokerTestServer(t)
	execRepo.items["ex-1"] = execution.Execution{ID: "ex-1", TaskID: "t1", OwnerID: "o1", Status: execution.StatusRunning, Attempt: 1, MaxAttempts: 2, ScheduledFor: time.Now().UTC()}
	queueRepo.msgs["ex-1"] = queue.QueueMessage{ID: "m1", ExecutionID: "ex-1", Capability: "c", Status: queue.StatusReserved, LeaseGeneration: 2, Attempts: 1}

	rec := doJSON(t, h, nethttp.MethodPost, "/api/v1/executions/ex-1/result", `{"lease_generation":2,"success":true,"artifact_uri":"s3://bucket/r.json"}`, map[string]string{"X-Debug-Principal-Id": "worker-1"})
	if rec.Code != nethttp.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	got := execRepo.items["ex-1"]
	if got.Status != execution.StatusCompleted {
		t.Fatalf("status=%s", got.Status)
	}
	if got.ResultRef == nil || *got.ResultRef != "s3://bucket/r.json" {
		t.Fatalf("result_ref=%v", got.ResultRef)
	}
	if !queueRepo.acked["ex-1"] {
		t.Fatalf("expected ack")
	}
}

func TestBrokerFinishFailurePersistsStatus(t *testing.T) {
	h, execRepo, queueRepo, _, _ := brokerTestServer(t)
	execRepo.items["ex-1"] = execution.Execution{ID: "ex-1", TaskID: "t1", OwnerID: "o1", Status: execution.StatusRunning, Attempt: 1, MaxAttempts: 2, ScheduledFor: time.Now().UTC()}
	queueRepo.msgs["ex-1"] = queue.QueueMessage{ID: "m1", ExecutionID: "ex-1", Capability: "c", Status: queue.StatusReserved, LeaseGeneration: 1, Attempts: 1}

	rec := doJSON(t, h, nethttp.MethodPost, "/api/v1/executions/ex-1/result", `{"lease_generation":1,"success":false}`, map[string]string{"X-Debug-Principal-Id": "worker-1"})
	if rec.Code != nethttp.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	got := execRepo.items["ex-1"]
	if got.Status != execution.StatusFailed {
		t.Fatalf("status=%s", got.Status)
	}
	if got.ErrorCode != nil && *got.ErrorCode == "error_code" {
		t.Fatalf("placeholder error_code persisted: %v", *got.ErrorCode)
	}
}

func TestBrokerCancelRunningPersistsRequest(t *testing.T) {
	h, execRepo, _, _, _ := brokerTestServer(t)

	// Register worker via handler so its stored ID matches the resolved principal.
	reg := doJSON(t, h, nethttp.MethodPost, "/api/v1/workers/register", `{"hostname":"w","version":"1","concurrency":1,"capabilities":["c"]}`, map[string]string{"X-Debug-Principal-Id": "worker-1"})
	if reg.Code != nethttp.StatusCreated {
		t.Fatalf("register status=%d body=%s", reg.Code, reg.Body.String())
	}
	var regOut map[string]any
	_ = json.Unmarshal(reg.Body.Bytes(), &regOut)
	wid, _ := regOut["worker_id"].(string)
	if wid == "" {
		t.Fatalf("missing worker_id: %v", regOut)
	}

	execRepo.items["ex-1"] = execution.Execution{ID: "ex-1", TaskID: "t1", OwnerID: "o1", Status: execution.StatusRunning, Attempt: 1, MaxAttempts: 2, WorkerID: &wid, ScheduledFor: time.Now().UTC()}

	rec := doJSON(t, h, nethttp.MethodPost, "/api/v1/executions/ex-1/cancel", `{}`, map[string]string{"X-Debug-Principal-Id": "owner-1"})
	if rec.Code != nethttp.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	got := execRepo.items["ex-1"]
	if got.CancelRequestedAt == nil {
		t.Fatalf("cancel_requested_at not persisted")
	}
	if got.Status != execution.StatusRunning {
		t.Fatalf("status changed: %s", got.Status)
	}

	hb := doJSON(t, h, nethttp.MethodPost, "/api/v1/workers/heartbeat", `{}`, map[string]string{"X-Debug-Principal-Id": "worker-1"})
	if hb.Code != nethttp.StatusOK {
		t.Fatalf("heartbeat status=%d body=%s", hb.Code, hb.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(hb.Body.Bytes(), &out)
	raw, _ := out["cancel_requested"].([]any)
	if len(raw) != 1 || raw[0] != "ex-1" {
		t.Fatalf("cancel_requested=%v", out["cancel_requested"])
	}
}

func TestBrokerAuthFailClosed(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	clk := brokerClock{t: now}
	execRepo, queueRepo, taskRepo, workerRepo := newFakeExecRepo(), newFakeQueueRepo(), &fakeTaskRepo{}, newFakeWorkerRepo()
	auth := NewFailClosedAuthResolver()
	consumeSvc := consuming.NewService(queueRepo, execRepo, taskRepo, clk)
	leaseSvc := leasing.NewService(queueRepo, execRepo, clk)
	workerSvc := workers.NewService(workerRepo, execRepo, clk)
	api := nethttp.NewServeMux()
	NewExecutionsBrokerHandler(consumeSvc, leaseSvc, auth).Register(api)
	NewWorkersHandler(workerSvc, consumeSvc, auth).Register(api)
	h := Mount(api, func(context.Context) error { return nil })

	rec := doJSON(t, h, nethttp.MethodPost, "/api/v1/workers/heartbeat", `{}`, nil)
	if rec.Code != nethttp.StatusUnauthorized && rec.Code != nethttp.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	// suppress unused import guard patterns if any; ensure base64 not required
	_ = base64.StdEncoding
	_ = strings.TrimSpace
}
