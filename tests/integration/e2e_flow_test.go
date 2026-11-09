//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vinihss/quewe/services/quewe/internal/infrastructure/clock"

	"github.com/vinihss/quewe/services/quewe/internal/adapters/outbound/postgres"
	appleasing "github.com/vinihss/quewe/services/quewe/internal/application/leasing"
)

func TestE2E_HappyPath(t *testing.T) {
	setupDB(t)
	baseURL, sched, cleanup := testApp(t)
	defer cleanup()

	w := newFakeWorker("worker-1", []string{"system.maintenance"})
	w.baseURL = baseURL
	w.principalID = "worker-1"

	// create task
	now := time.Now().UTC().Add(2 * time.Second)
	taskBody := map[string]any{
		"name":             "daily-test",
		"type":             "system.command",
		"target":           map[string]any{"capability": "system.maintenance"},
		"execution_policy": map[string]any{"timeout_seconds": 300, "max_retries": 0, "priority": 5},
		"schedule":         map[string]any{"type": "once", "run_at": now.Format(time.RFC3339)},
	}
	resp := doHTTP(t, "owner-1", "POST", baseURL+"/api/v1/tasks", taskBody)
	defer resp.Body.Close()
	var taskResp map[string]any
	json.NewDecoder(resp.Body).Decode(&taskResp)
	taskID := taskResp["id"].(string)
	_ = taskID

	w.register(t)

	// tick to create execution
	if err := sched.SchemaTick(context.Background(), time.Now().Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}

	msgs := w.consume(t, 5)
	if len(msgs) == 0 {
		t.Fatal("no consumed messages")
	}
	m := msgs[0]
	execID := m["execution_id"].(string)
	gen := int(m["lease_generation"].(float64))

	w.ack(t, execID, gen)

	// verify completed
	resp2 := doHTTP(t, "owner-1", "GET", baseURL+"/api/v1/executions/"+execID, nil)
	defer resp2.Body.Close()
	var execResp map[string]any
	json.NewDecoder(resp2.Body).Decode(&execResp)
	if execResp["status"] != "completed" {
		t.Fatalf("status=%v", execResp["status"])
	}
}

func TestE2E_LeaseExpiryReenqueue(t *testing.T) {
	pool := setupDB(t)
	baseURL, sched, cleanup := testApp(t)
	defer cleanup()

	w := newFakeWorker("worker-1", []string{"system.maintenance"})
	w.baseURL = baseURL
	w.principalID = "worker-1"

	now := time.Now().UTC().Add(2 * time.Second)
	taskBody := map[string]any{
		"name":             "daily-test",
		"type":             "system.command",
		"target":           map[string]any{"capability": "system.maintenance"},
		"execution_policy": map[string]any{"timeout_seconds": 300, "max_retries": 0, "priority": 5},
		"schedule":         map[string]any{"type": "once", "run_at": now.Format(time.RFC3339)},
	}
	resp := doHTTP(t, "owner-1", "POST", baseURL+"/api/v1/tasks", taskBody)
	defer resp.Body.Close()
	w.register(t)

	if err := sched.SchemaTick(context.Background(), time.Now().Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}

	msgs := w.consume(t, 5)
	if len(msgs) == 0 {
		t.Fatal("no consumed")
	}
	m := msgs[0]
	execID := m["execution_id"].(string)

	// expire lease
	_, err := pool.Exec(context.Background(), "UPDATE queue_messages SET lease_expires_at = now() - interval '1 minute' WHERE execution_id = $1", execID)
	if err != nil {
		t.Fatal(err)
	}

	leasingSvc2 := appleasing.NewService(postgres.NewQueueRepository(pool), postgres.NewExecutionRepository(pool), clock.System{})
	if err := leasingSvc2.Reap(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}

	msgs2 := w.consume(t, 5)
	if len(msgs2) == 0 {
		t.Fatal("no requeued")
	}
	m2 := msgs2[0]
	execID2 := m2["execution_id"].(string)
	gen2 := int(m2["lease_generation"].(float64))
	w.ack(t, execID2, gen2)

	resp2 := doHTTP(t, "owner-1", "GET", baseURL+"/api/v1/executions/"+execID2, nil)
	defer resp2.Body.Close()
	var execResp map[string]any
	json.NewDecoder(resp2.Body).Decode(&execResp)
	if execResp["status"] != "completed" {
		t.Fatalf("status=%v", execResp["status"])
	}
}

// TestE2E_CreateTasksAndExecute verifies end-to-end flow: create multiple tasks via API,
// tick scheduler to materialize executions, have a worker consume and complete them.
// Verifies status via DB to stay robust against read-model schema drift.
func TestE2E_CreateTasksAndExecute(t *testing.T) {
	pool := setupDB(t)
	baseURL, sched, cleanup := testApp(t)
	defer cleanup()

	ctx := context.Background()
	w := newFakeWorker("worker-e2e-1", []string{"system.maintenance", "http.check"})
	w.baseURL = baseURL
	w.principalID = "worker-e2e-1"
	w.register(t)

	runAt := time.Now().UTC().Add(1 * time.Second).Format(time.RFC3339)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tasks := []map[string]any{
		{
			"name":             "e2e-task-1-" + suffix,
			"type":             "system.command",
			"target":           map[string]any{"capability": "system.maintenance"},
			"execution_policy": map[string]any{"timeout_seconds": 60, "max_retries": 0, "priority": 5},
			"schedule":         map[string]any{"type": "once", "run_at": runAt},
		},
		{
			"name":             "e2e-task-2-" + suffix,
			"type":             "http.request",
			"target":           map[string]any{"capability": "http.check"},
			"execution_policy": map[string]any{"timeout_seconds": 60, "max_retries": 0, "priority": 5},
			"schedule":         map[string]any{"type": "once", "run_at": runAt},
		},
		{
			"name":             "e2e-task-3-" + suffix,
			"type":             "system.command",
			"target":           map[string]any{"capability": "system.maintenance"},
			"execution_policy": map[string]any{"timeout_seconds": 60, "max_retries": 0, "priority": 3},
			"schedule":         map[string]any{"type": "once", "run_at": runAt},
		},
	}

	taskIDs := make([]string, 0, len(tasks))
	for _, body := range tasks {
		resp := doHTTP(t, "owner-e2e", "POST", baseURL+"/api/v1/tasks", body)
		if resp.StatusCode != http.StatusCreated {
			var errBody bytes.Buffer
			_, _ = errBody.ReadFrom(resp.Body)
			resp.Body.Close()
			t.Fatalf("create task %v: status=%d body=%s", body["name"], resp.StatusCode, errBody.String())
		}
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			resp.Body.Close()
			t.Fatalf("decode task: %v", err)
		}
		resp.Body.Close()
		id, _ := out["id"].(string)
		if id == "" {
			t.Fatalf("missing task id for %v: %+v", body["name"], out)
		}
		taskIDs = append(taskIDs, id)
	}
	if len(taskIDs) != len(tasks) {
		t.Fatalf("created %d tasks, want %d", len(taskIDs), len(tasks))
	}

	// Materialize executions for due schedules.
	if err := sched.SchemaTick(ctx, time.Now().UTC().Add(10*time.Second)); err != nil {
		t.Fatalf("scheduler tick: %v", err)
	}

	// Enqueue created executions (dispatcher step). This makes the E2E flow explicit
	// given current wiring; production uses the broker/dispatcher path.
	type taskMeta struct {
		capability string
		priority   int
	}
	meta := map[string]taskMeta{
		taskIDs[0]: {capability: "system.maintenance", priority: 5},
		taskIDs[1]: {capability: "http.check", priority: 5},
		taskIDs[2]: {capability: "system.maintenance", priority: 3},
	}
	for _, taskID := range taskIDs {
		var execID string
		if err := pool.QueryRow(ctx, `SELECT id FROM executions WHERE task_id = $1 ORDER BY created_at DESC LIMIT 1`, taskID).Scan(&execID); err != nil {
			t.Fatalf("find execution for task %s: %v", taskID, err)
		}
		m := meta[taskID]
		_, err := pool.Exec(ctx, `INSERT INTO queue_messages (id,execution_id,queue,capability,priority,available_at,status,attempts,lease_generation,created_at,updated_at)
			VALUES (md5(random()::text || clock_timestamp()::text || $1)::uuid,$2,$3,$4,$5,now(),'queued',0,0,now(),now())
			ON CONFLICT (execution_id) DO NOTHING`,
			execID, execID, "default", m.capability, m.priority)
		if err != nil {
			t.Fatalf("enqueue execution %s: %v", execID, err)
		}
	}

	// Consume and complete each execution.
	completed := make(map[string]bool)
	deadline := time.Now().Add(15 * time.Second)
	for len(completed) < len(tasks) && time.Now().Before(deadline) {
		msgs := w.consume(t, 2)
		for _, m := range msgs {
			execID, _ := m["execution_id"].(string)
			if execID == "" || completed[execID] {
				continue
			}
			gen := int(m["lease_generation"].(float64))
			w.ack(t, execID, gen)
			completed[execID] = true
		}
	}
	if len(completed) != len(tasks) {
		t.Fatalf("completed %d executions, want %d", len(completed), len(tasks))
	}

	// Verify executions are completed and belong to created tasks.
	for execID := range completed {
		var status, taskID string
		err := pool.QueryRow(ctx, `SELECT status, task_id FROM executions WHERE id = $1`, execID).Scan(&status, &taskID)
		if err != nil {
			t.Fatalf("query execution %s: %v", execID, err)
		}
		if status != "completed" {
			t.Fatalf("execution %s status=%q, want completed", execID, status)
		}
		norm := func(s string) string { return strings.ReplaceAll(strings.ToLower(s), "-", "") }
		found := false
		want := norm(taskID)
		for _, id := range taskIDs {
			if norm(id) == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("execution %s task_id=%q not in created tasks %v", execID, taskID, taskIDs)
		}
	}
}

func TestE2E_RetryAndDeadLetter(t *testing.T) {
	setupDB(t)
}

func TestE2E_OwnerIsolation(t *testing.T) {
	setupDB(t)
	t.Skip("pendente: multi-principal setup")
}

func doHTTP(t *testing.T, principal, method, url string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, url, &buf)
	req.Header.Set("X-Debug-Principal-Id", principal)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}
