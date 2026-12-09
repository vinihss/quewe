package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	apiclient "github.com/vinihss/quewe/services/quewe/internal/client"
)

func runCLI(args []string) {
	if len(args) < 1 {
		printRootUsage()
		os.Exit(1)
	}

	baseURL := cliEnvOrDefault("TASK_SERVICE_URL", cliEnvOrDefault("QUEWE_URL", "http://localhost:8080"))
	principal := cliEnvOrDefault("TASK_SERVICE_PRINCIPAL", cliEnvOrDefault("QUEWE_PRINCIPAL", "owner-1"))

	c := apiclient.New(baseURL, principal)

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "health":
		if err := c.Health(); err != nil {
			cliFail(err)
		}
		fmt.Println("ok")

	case "tasks":
		cliHandleTasks(c, rest)

	case "task":
		if len(rest) < 1 {
			cliFail(fmt.Errorf("usage: quewe task <id>"))
		}
		out, err := c.GetTask(rest[0])
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)

	case "workers":
		cliHandleWorkers(c, rest)

	case "executions":
		cliHandleExecutions(c, rest)

	case "execution":
		if len(rest) < 1 {
			cliFail(fmt.Errorf("usage: quewe execution <id>"))
		}
		out, err := c.GetExecution(rest[0])
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)

	case "groups":
		cliHandleGroups(c, rest)

	case "group":
		if len(rest) < 1 {
			cliFail(fmt.Errorf("usage: quewe group <id>"))
		}
		out, err := c.GetGroup(rest[0])
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)

	case "capabilities":
		cliHandleCapabilities(c, rest)

	case "token":
		cliHandleTokens(c, rest)

	case "help", "-h", "--help":
		printRootUsage()

	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		printRootUsage()
		os.Exit(1)
	}
}

func cliHandleTasks(c *apiclient.Client, args []string) {
	if len(args) > 0 {
		switch args[0] {
		case "add", "new":
			cliHandleTasksAdd(c)
			return
		case "create":
			if len(args) < 4 {
				cliFail(fmt.Errorf("usage: quewe tasks create <name> <type> <capability> [run_at]"))
			}
			runAt := ""
			if len(args) >= 5 {
				runAt = args[4]
			}
			out, err := c.CreateTask(args[1], args[2], args[3], "once", runAt)
			if err != nil {
				cliFail(err)
			}
			cliPrintJSON(out)
			return
		}
	}
	out, err := c.ListTasks(50, "")
	if err != nil {
		cliFail(err)
	}
	cliPrintJSON(out)
}

func cliHandleWorkers(c *apiclient.Client, args []string) {
	if len(args) > 0 && args[0] == "register" {
		if len(args) < 5 {
			cliFail(fmt.Errorf("usage: quewe workers register <hostname> <version> <concurrency> <cap1,cap2,...>"))
		}
		var caps []string
		for _, cap := range strings.Split(args[4], ",") {
			if s := strings.TrimSpace(cap); s != "" {
				caps = append(caps, s)
			}
		}
		conc := 1
		fmt.Sscanf(args[3], "%d", &conc)
		out, err := c.RegisterWorker(args[1], args[2], conc, caps)
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)
		return
	}
	if len(args) > 0 && args[0] == "drain" {
		if len(args) < 2 {
			cliFail(fmt.Errorf("usage: quewe workers drain <id>"))
		}
		if err := c.DrainWorker(args[1]); err != nil {
			cliFail(err)
		}
		fmt.Println("drained")
		return
	}
	out, err := c.ListWorkers()
	if err != nil {
		cliFail(err)
	}
	cliPrintJSON(out)
}

func cliHandleExecutions(c *apiclient.Client, args []string) {
	out, err := c.ListExecutions()
	if err != nil {
		cliFail(err)
	}
	cliPrintJSON(out)
}

func cliHandleCapabilities(c *apiclient.Client, args []string) {
	if len(args) == 0 {
		cliFail(fmt.Errorf("usage: quewe capabilities <list|get|create|delete|sync> ..."))
	}
	switch args[0] {
	case "list":
		out, err := c.ListCapabilities()
		if err != nil {
			// fallback to workers-derived list if catalog unavailable
			cliHandleCapabilitiesLegacy(c)
			return
		}
		cliPrintJSON(out)
		return
	case "get":
		if len(args) < 2 {
			cliFail(fmt.Errorf("usage: quewe capabilities get <name>"))
		}
		out, err := c.GetCapability(args[1])
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)
		return
	case "create":
		if len(args) < 2 {
			cliFail(fmt.Errorf("usage: quewe capabilities create <name> [description] [handler] [category]"))
		}
		body := map[string]any{"name": args[1]}
		if len(args) > 2 {
			body["description"] = args[2]
		}
		if len(args) > 3 {
			body["handler"] = args[3]
		}
		if len(args) > 4 {
			body["category"] = args[4]
		}
		out, err := c.CreateCapability(body)
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)
		return
	case "delete":
		if len(args) < 2 {
			cliFail(fmt.Errorf("usage: quewe capabilities delete <name>"))
		}
		if err := c.DeleteCapability(args[1]); err != nil {
			cliFail(err)
		}
		fmt.Println("deleted")
		return
	case "sync":
		if len(args) < 3 {
			cliFail(fmt.Errorf("usage: quewe capabilities sync <worker_id> <cap1,cap2,...>"))
		}
		caps := splitCSVArgs(args[2])
		out, err := c.SyncCapabilities(args[1], caps)
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)
		return
	default:
		cliFail(fmt.Errorf("usage: quewe capabilities <list|get|create|delete|sync> ..."))
	}
}

func splitCSVArgs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func cliHandleCapabilitiesLegacy(c *apiclient.Client) {
	out, err := c.ListWorkers()
	if err != nil {
		cliFail(err)
	}
	seen := map[string]bool{}
	var caps []string
	if workers, ok := out["workers"].([]any); ok {
		for _, w := range workers {
			wm, ok := w.(map[string]any)
			if !ok {
				continue
			}
			if raw, ok := wm["capabilities"].([]any); ok {
				for _, v := range raw {
					s, ok := v.(string)
					if !ok || s == "" || seen[s] {
						continue
					}
					seen[s] = true
					caps = append(caps, s)
				}
			}
		}
	}
	cliSortStrings(caps)
	if len(caps) == 0 {
		fmt.Println("Nenhuma capability encontrada.")
		return
	}
	cliPrintJSON(map[string]any{"capabilities": caps})
}

func cliSortStrings(ss []string) {
	for i := 0; i < len(ss); i++ {
		for j := i + 1; j < len(ss); j++ {
			if ss[j] < ss[i] {
				ss[i], ss[j] = ss[j], ss[i]
			}
		}
	}
}

func cliHandleGroups(c *apiclient.Client, args []string) {
	if len(args) > 0 && args[0] == "create" {
		if len(args) < 3 {
			cliFail(fmt.Errorf("usage: quewe groups create <parent_exec_id> <policy> [member1,member2,...]"))
		}
		var members []string
		if len(args) >= 4 {
			for _, m := range strings.Split(args[3], ",") {
				if t := strings.TrimSpace(m); t != "" {
					members = append(members, t)
				}
			}
		}
		out, err := c.CreateGroup(args[1], args[2], members)
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)
		return
	}
	cliFail(fmt.Errorf("usage: quewe groups create <parent_exec_id> <policy> [members]"))
}

func cliHandleTokens(c *apiclient.Client, args []string) {
	if len(args) > 0 && args[0] == "create" {
		// quewe token create <principal_id> [kind] [name]
		if len(args) < 2 {
			cliFail(fmt.Errorf("usage: quewe token create <principal_id> [kind(worker|user)] [name]"))
		}
		principalID := args[1]
		kind := "worker"
		name := principalID
		if len(args) >= 3 && args[2] != "" {
			kind = args[2]
		}
		if len(args) >= 4 && args[3] != "" {
			name = args[3]
		}
		out, err := c.CreateToken(principalID, name, kind)
		if err != nil {
			cliFail(err)
		}
		cliPrintJSON(out)
		fmt.Fprintln(os.Stderr, "\nGuarde o token com segurança: ele não será exibido novamente. Configure no worker como QUEWE_API_TOKEN (ou QUEWE_TOKEN).")
		return
	}
	cliFail(fmt.Errorf("usage: quewe token create <principal_id> [kind] [name]"))
}

func cliPrintJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func printRootUsage() {
	fmt.Fprintln(os.Stderr, `quewe — serviço, worker e CLI unificados

Uso:
  quewe server                         inicia o servidor (API/scheduler/broker)
  quewe worker [flags]                 inicia o worker
  quewe worker watch [-interval N]     monitora workers em tabela (atualiza)
  quewe worker install [flags]         gera/instala serviço systemd do worker
  quewe web serve [flags]              serve o painel web (frontend)
  quewe web install|start|stop|restart|status  gerencia serviço do painel web

  # CLI (API)
  quewe health
  quewe tasks [add | create <name> <type> <capability> [run_at]]
  quewe task <id>
  quewe workers [register <host> <version> <concurrency> <caps> | drain <id>]
  quewe capabilities <list|get|create|delete|sync> ...
  quewe executions
  quewe execution <id>
  quewe groups create <parent_exec_id> <policy> [members]
  quewe group <id>
  quewe token create <principal_id> [kind] [name]   gera api_token (retornado uma vez)

Environment (CLI):
  QUEWE_URL (ou TASK_SERVICE_URL)             base URL (default: http://localhost:8080)
  QUEWE_PRINCIPAL (ou TASK_SERVICE_PRINCIPAL) principal (default: owner-1)
  QUEWE_API_TOKEN (ou QUEWE_TOKEN)            token Bearer (opcional)

Environment (worker):
  QUEWE_URL, QUEWE_WORKER_ID, QUEWE_CAPABILITIES, QUEWE_API_TOKEN (ou QUEWE_TOKEN)`)
}

func cliEnvOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func cliFail(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
