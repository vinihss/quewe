package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/gorilla/websocket"
	apiclient "github.com/vinihss/quewe/services/quewe/internal/client"
)

type workerHTTPClient struct {
	base      string
	principal string
	token     string
	http      *http.Client
}

func runWorker(args []string) {
	if len(args) > 0 && args[0] == "worker" {
		args = args[1:]
	}
	if len(args) > 0 {
		switch args[0] {
		case "install", "service":
			runWorkerInstall(args[1:])
			return
		case "watch":
			runWorkerWatch(args[1:])
			return
		case "help", "-h", "--help":
			printWorkerHelp()
			return
		}
	}

	fs := flag.NewFlagSet("worker", flag.ExitOnError)
	id := fs.String("id", workerEnv("QUEWE_WORKER_ID", "worker-demo-1"), "worker/principal id")
	capsFlag := fs.String("capabilities", workerEnv("QUEWE_CAPABILITIES", "system.command,system.maintenance"), "comma-separated capabilities")
	base := fs.String("url", workerEnv("QUEWE_URL", "http://localhost:8087"), "quewe base URL")
	hostname, _ := os.Hostname()
	host := fs.String("hostname", hostname, "worker hostname")
	conc := fs.Int("concurrency", 1, "concurrency")
	_ = fs.Parse(args)

	caps := splitCSV(*capsFlag)
	if len(caps) == 0 {
		fmt.Fprintln(os.Stderr, "at least one capability is required")
		os.Exit(1)
	}
	token := workerEnv("QUEWE_API_TOKEN", workerEnv("QUEWE_TOKEN", ""))
	c := &workerHTTPClient{base: strings.TrimRight(*base, "/"), principal: *id, token: token, http: &http.Client{Timeout: 60 * time.Second}}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := c.register(*id, *host, "0.1.0", *conc, caps); err != nil {
		fmt.Fprintln(os.Stderr, "register:", err)
		os.Exit(1)
	}
	fmt.Println("registered", *id, "caps=", strings.Join(caps, ","))
	if err := c.syncCapabilities(*id, caps); err != nil {
		fmt.Fprintln(os.Stderr, "sync capabilities:", err)
	} else {
		// captura versão do catálogo para habilitar auto-update via heartbeat
		c.heartbeatOnce(*id, caps)
	}

	go c.heartbeatLoop(ctx, *id, caps)

	fmt.Println("consuming...")
	for {
		if ctx.Err() != nil {
			return
		}
		msgs, err := c.consume(caps, 1, 20)
		if err != nil {
			fmt.Fprintln(os.Stderr, "consume:", err)
			select {
			case <-time.After(2 * time.Second):
			case <-ctx.Done():
				return
			}
			continue
		}
		for _, m := range msgs {
			c.process(*id, m)
		}
	}
}

func printWorkerHelp() {
	fmt.Println(`quewe worker — worker de referência para o quewe

Uso:
  quewe worker [flags]                 inicia o worker (loop de consumo)
  quewe worker watch                   monitora workers em tabela (atualiza)
  quewe worker install [flags]         gera/instala unit systemd
  quewe worker service [flags]         alias de install

Flags (modo worker):
  -id            worker/principal id (env QUEWE_WORKER_ID, default worker-demo-1)
  -capabilities  capabilities separadas por vírgula (env QUEWE_CAPABILITIES)
  -url           base URL do quewe (env QUEWE_URL, default http://localhost:8087)
  -hostname      hostname do worker
  -concurrency   concorrência (default 1)

Flags (watch):
  -interval      intervalo de atualização em segundos (default 2)

Flags (install):
  -name          nome do serviço (default quewe-worker)
  -user          gera/instala como serviço de usuário (~/.config/systemd/user)
  -system        gera/instala como serviço de sistema (default)
  -bin           caminho do binário (default: executável atual)
  -id            QUEWE_WORKER_ID
  -capabilities  QUEWE_CAPABILITIES
  -url           QUEWE_URL
  -workdir       WorkingDirectory (default: diretório do binário)
  -print         apenas imprime a unit (default quando sem -write)
  -write         escreve a unit no caminho padrão do systemd
  -enable        com -write: executa daemon-reload e enable --now`)
}

type workerWatchRow struct {
	ID       string
	Status   string
	Name     string
	Host     string
	Type     string
	Caps     string
	LastExec string
}

func runWorkerWatch(args []string) {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	interval := fs.Int("interval", 2, "refresh interval seconds")
	_ = fs.Parse(args)
	if *interval <= 0 {
		*interval = 2
	}

	baseURL := workerEnv("QUEWE_URL", cliEnvOrDefault("TASK_SERVICE_URL", "http://localhost:8087"))
	principal := workerEnv("QUEWE_PRINCIPAL", cliEnvOrDefault("TASK_SERVICE_PRINCIPAL", "owner-1"))
	c := apiclient.New(baseURL, principal)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ticker := time.NewTicker(time.Duration(*interval) * time.Second)
	defer ticker.Stop()

	render := func() {
		fmt.Print("\033[H\033[2J")
		fmt.Printf("quewe worker watch — %s (cada %ds, Ctrl+C para sair)\n\n", time.Now().Format("15:04:05"), *interval)
		if err := renderWorkerWatch(c); err != nil {
			fmt.Fprintln(os.Stderr, "erro:", err)
		}
	}

	render()
	for {
		select {
		case <-ctx.Done():
			fmt.Println()
			return
		case <-ticker.C:
			render()
		}
	}
}

func renderWorkerWatch(c *apiclient.Client) error {
	wout, err := c.ListWorkers()
	if err != nil {
		return err
	}
	eout, _ := c.ListExecutions() // best-effort: para "última execução"
	lastExec := map[string]string{}
	if items, ok := eout["items"].([]any); ok {
		// assume items em ordem relevante; varre e mantém a mais recente por worker_id
		latest := map[string]time.Time{}
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			wid, _ := m["worker_id"].(string)
			if wid == "" {
				continue
			}
			ts := pickExecTime(m)
			if prev, ok := latest[wid]; !ok || ts.After(prev) {
				latest[wid] = ts
				id, _ := m["id"].(string)
				st, _ := m["status"].(string)
				lastExec[wid] = fmt.Sprintf("%s %s %s", shortID(id), st, ts.Local().Format("15:04:05"))
			}
		}
	}

	var rows []workerWatchRow
	if workers, ok := wout["workers"].([]any); ok {
		for _, w := range workers {
			wm, ok := w.(map[string]any)
			if !ok {
				continue
			}
			id, _ := wm["worker_id"].(string)
			status, _ := wm["status"].(string)
			host, _ := wm["hostname"].(string)
			ver, _ := wm["version"].(string)
			name := host
			if meta, ok := wm["metadata"].(map[string]any); ok {
				if n, _ := meta["name"].(string); n != "" {
					name = n
				}
			}
			capsStr := "-"
			if raw, ok := wm["capabilities"].([]any); ok {
				var caps []string
				for _, v := range raw {
					if s, _ := v.(string); s != "" {
						caps = append(caps, s)
					}
				}
				sort.Strings(caps)
				if len(caps) > 0 {
					capsStr = strings.Join(caps, ",")
				}
			}
			le := lastExec[id]
			if le == "" {
				le = "-"
			}
			rows = append(rows, workerWatchRow{
				ID: shortID(id), Status: status, Name: name, Host: host, Type: ver, Caps: capsStr, LastExec: le,
			})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSTATUS\tNOME\tHOST\tTYPE\tCAPABILITIES\tÚLTIMA EXECUÇÃO")
	fmt.Fprintln(w, "--\t------\t----\t----\t----\t------------\t---------------")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.ID, r.Status, r.Name, r.Host, r.Type, r.Caps, r.LastExec)
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "(nenhum worker registrado)\t\t\t\t\t\t")
	}
	w.Flush()
	fmt.Printf("\nTotal: %d worker(s)\n", len(rows))
	return nil
}

func pickExecTime(m map[string]any) time.Time {
	for _, k := range []string{"updated_at", "finished_at", "started_at", "created_at"} {
		if s, _ := m[k].(string); s != "" {
			if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return t
			}
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

func shortID(id string) string {
	if len(id) <= 12 {
		return id
	}
	return id[:12]
}

func runWorkerInstall(args []string) {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	name := fs.String("name", workerEnv("QUEWE_SERVICE_NAME", "quewe-worker"), "service name")
	user := fs.Bool("user", false, "install as user service")
	system := fs.Bool("system", true, "install as system service")
	bin := fs.String("bin", "", "path to quewe binary")
	id := fs.String("id", workerEnv("QUEWE_WORKER_ID", "worker-demo-1"), "worker id")
	caps := fs.String("capabilities", workerEnv("QUEWE_CAPABILITIES", "system.command,system.maintenance"), "capabilities")
	url := fs.String("url", workerEnv("QUEWE_URL", "http://localhost:8087"), "quewe url")
	workdir := fs.String("workdir", "", "working directory")
	write := fs.Bool("write", false, "write unit file")
	enable := fs.Bool("enable", false, "daemon-reload and enable --now (with -write)")
	printOnly := fs.Bool("print", false, "print unit")
	_ = fs.Parse(args)
	if *user {
		*system = false
	}
	if *bin == "" {
		exe, err := os.Executable()
		if err == nil {
			*bin = exe
		} else {
			*bin = "/usr/local/bin/quewe"
		}
	}
	if *workdir == "" {
		*workdir = dirOf(*bin)
	}
	unit := systemdUnit(*name, *bin, *workdir, *id, *caps, *url)
	if !*write || *printOnly {
		fmt.Print(unit)
		if !*write {
			return
		}
	}
	path := unitPath(*name, *user)
	if err := os.MkdirAll(dirOf(path), 0755); err != nil {
		fmt.Fprintln(os.Stderr, "mkdir:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(path, []byte(unit), 0644); err != nil {
		fmt.Fprintln(os.Stderr, "write unit:", err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "unit written to", path)
	if *enable {
		if err := enableService(*name, *user); err != nil {
			fmt.Fprintln(os.Stderr, "enable:", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "service enabled and started")
	} else {
		if *user {
			fmt.Fprintln(os.Stderr, "run: systemctl --user daemon-reload && systemctl --user enable --now", *name)
		} else {
			fmt.Fprintln(os.Stderr, "run: sudo systemctl daemon-reload && sudo systemctl enable --now", *name)
		}
	}
}

func guiSessionEnvs() string {
	// Inclui variáveis da sessão gráfica quando disponíveis (útil para notify-send/GUI em serviço --user).
	var b strings.Builder
	add := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			b.WriteString("Environment=" + k + "=" + v + "\n")
		}
	}
	add("DISPLAY", os.Getenv("DISPLAY"))
	add("WAYLAND_DISPLAY", os.Getenv("WAYLAND_DISPLAY"))
	xdg := os.Getenv("XDG_RUNTIME_DIR")
	if xdg == "" && os.Geteuid() > 0 {
		xdg = fmt.Sprintf("/run/user/%d", os.Geteuid())
	} else if xdg == "" {
		// root/system service: não assume sessão gráfica
		xdg = ""
	}
	if xdg != "" {
		add("XDG_RUNTIME_DIR", xdg)
	}
	dbus := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if dbus == "" && xdg != "" {
		dbus = "unix:path=" + xdg + "/bus"
	}
	add("DBUS_SESSION_BUS_ADDRESS", dbus)
	return b.String()
}

func systemdUnit(name, bin, workdir, id, caps, url string) string {
	return fmt.Sprintf(`[Unit]
Description=Quewe worker (%s)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=%s
Environment=QUEWE_URL=%s
Environment=QUEWE_WORKER_ID=%s
Environment=QUEWE_CAPABILITIES=%s
%sExecStart=%s worker
Restart=always
RestartSec=2

[Install]
WantedBy=%s
`, name, workdir, url, id, caps, guiSessionEnvs(), bin, wantedBy())
}

func wantedBy() string {
	if os.Geteuid() == 0 {
		return "multi-user.target"
	}
	return "default.target"
}

func unitPath(name string, user bool) string {
	if user || os.Geteuid() != 0 {
		home, _ := os.UserHomeDir()
		return home + "/.config/systemd/user/" + name + ".service"
	}
	return "/etc/systemd/system/" + name + ".service"
}

func dirOf(path string) string {
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return "."
	}
	return path[:i]
}

func enableService(name string, user bool) error {
	if user || os.Geteuid() != 0 {
		if err := exec.Command("systemctl", "--user", "daemon-reload").Run(); err != nil {
			return err
		}
		return exec.Command("systemctl", "--user", "enable", "--now", name).Run()
	}
	if err := exec.Command("systemctl", "daemon-reload").Run(); err != nil {
		return err
	}
	return exec.Command("systemctl", "enable", "--now", name).Run()
}

type workerMessage struct {
	MessageID       string         `json:"message_id"`
	ExecutionID     string         `json:"execution_id"`
	TaskID          string         `json:"task_id"`
	Type            string         `json:"type"`
	Capability      string         `json:"capability"`
	Attempt         int            `json:"attempt"`
	MaxAttempts     int            `json:"max_attempts"`
	LeaseGeneration int            `json:"lease_generation"`
	LeaseExpiresAt  string         `json:"lease_expires_at"`
	TimeoutSeconds  int            `json:"timeout_seconds"`
	Payload         map[string]any `json:"payload"`
}

func (c *workerHTTPClient) process(workerID string, m workerMessage) {
	fmt.Printf("exec=%s cap=%s type=%s attempt=%d payload=%v\n", m.ExecutionID, m.Capability, m.Type, m.Attempt, m.Payload)
	result, err := handleWorkerMessage(workerID, m)
	if err != nil {
		fmt.Println("failed:", err)
		if nerr := c.nack(m.ExecutionID, m.LeaseGeneration, "handler_error", err.Error(), m.Attempt < m.MaxAttempts); nerr != nil {
			fmt.Fprintln(os.Stderr, "nack:", nerr)
		}
		return
	}
	if err := c.ack(m.ExecutionID, m.LeaseGeneration, result); err != nil {
		fmt.Fprintln(os.Stderr, "ack:", err)
		return
	}
	fmt.Println("acked", m.ExecutionID)
}

func handleWorkerMessage(workerID string, m workerMessage) (map[string]any, error) {
	cfg := capConfigFor(workerID, m.Capability)
	payload := effectivePayload(cfg, m.Payload)
	switch m.Capability {
	case "system.command", "bash":
		cmdStr, _ := payload["command"].(string)
		if strings.TrimSpace(cmdStr) == "" {
			return nil, fmt.Errorf("payload.command is required")
		}
		out, err := exec.Command("sh", "-c", cmdStr).CombinedOutput()
		res := map[string]any{"output": string(out)}
		if err != nil {
			return res, fmt.Errorf("command failed: %w: %s", err, string(out))
		}
		return res, nil

	case "echo":
		msg, _ := payload["message"].(string)
		if msg == "" {
			msg = fmt.Sprintf("%v", payload)
		}
		fmt.Println("ECHO:", msg)
		return map[string]any{"echo": msg}, nil

	case "alert":
		title, _ := payload["title"].(string)
		if strings.TrimSpace(title) == "" {
			title = "Quewe"
		}
		msg, _ := payload["message"].(string)
		if strings.TrimSpace(msg) == "" {
			msg = "Alerta"
		}
		urg, _ := payload["urgency"].(string)
		args := []string{}
		if urg != "" {
			args = append(args, "-u", urg)
		}
		args = append(args, title, msg)
		if _, err := exec.LookPath("notify-send"); err == nil {
			out, err := exec.Command("notify-send", args...).CombinedOutput()
			if err != nil {
				return map[string]any{"output": string(out)}, fmt.Errorf("notify-send failed: %w: %s", err, string(out))
			}
			return map[string]any{"status": "ok", "title": title, "message": msg}, nil
		}
		if _, err := exec.LookPath("zenity"); err == nil {
			out, err := exec.Command("zenity", "--info", "--title="+title, "--text="+msg).CombinedOutput()
			if err != nil {
				return map[string]any{"output": string(out)}, fmt.Errorf("zenity failed: %w: %s", err, string(out))
			}
			return map[string]any{"status": "ok", "title": title, "message": msg}, nil
		}
		fmt.Printf("ALERT [%s]: %s\n", title, msg)
		return map[string]any{"status": "printed", "title": title, "message": msg}, nil

	case "curl":
		url, _ := payload["url"].(string)
		if strings.TrimSpace(url) == "" {
			return nil, fmt.Errorf("payload.url is required")
		}
		method, _ := payload["method"].(string)
		if method == "" {
			method = "GET"
		}
		bodyStr, _ := payload["body"].(string)
		var reqBody io.Reader
		if bodyStr != "" {
			reqBody = strings.NewReader(bodyStr)
		}
		req, err := http.NewRequest(method, url, reqBody)
		if err != nil {
			return nil, err
		}
		if hdrs, ok := payload["headers"].(map[string]any); ok {
			for k, v := range hdrs {
				req.Header.Set(k, fmt.Sprintf("%v", v))
			}
		}
		timeout := 30
		if t := intFromAny(payload["timeout_seconds"], 0); t > 0 {
			timeout = t
		}
		client := &http.Client{Timeout: time.Duration(timeout) * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return map[string]any{"status_code": resp.StatusCode, "body": string(b)}, nil

	case "office.gateway":
		return handleOfficeGateway(payload, cfg)

	case "office.telegram":
		return handleOfficeTelegram(payload, cfg)

	case "office.raggai":
		return handleOfficeRaggai(payload, cfg)

	case "office.opencode":
		return handleOfficeOpencode(payload, cfg)

	case "system.maintenance", "http.check", "research.web", "integration.webhook":
		return map[string]any{"status": "ok", "handled_by": "demo-worker", "capability": m.Capability, "payload": payload}, nil

	default:
		return nil, fmt.Errorf("capability não suportada por este worker: %s", m.Capability)
	}
}

func capConfigFor(workerID, capability string) workerCapConfig {
	if workerID == "" || capability == "" {
		return workerCapConfig{}
	}
	f := loadWorkerCapFile(workerConfigPath(workerID))
	if f.Capabilities == nil {
		return workerCapConfig{}
	}
	return f.Capabilities[capability]
}

func effectivePayload(cfg workerCapConfig, payload map[string]any) map[string]any {
	out := map[string]any{}
	mergeAny(out, cfg.Defaults)
	mergeAny(out, cfg.Params)
	mergeAny(out, cfg.Overrides)
	for k, v := range payload {
		out[k] = v
	}
	return out
}

func mergeAny(dst map[string]any, src any) {
	m, ok := src.(map[string]any)
	if !ok || m == nil {
		return
	}
	for k, v := range m {
		dst[k] = v
	}
}

func resolveSecretRef(cfg workerCapConfig, payload map[string]any, key string) string {
	if v, _ := payload[key].(string); strings.TrimSpace(v) != "" {
		return v
	}
	if ref, _ := payload[key+"_ref"].(string); strings.TrimSpace(ref) != "" {
		if v := os.Getenv(ref); v != "" {
			return v
		}
	}
	for _, src := range []any{cfg.Overrides, cfg.Params, cfg.Defaults} {
		if m, ok := src.(map[string]any); ok {
			if ref, _ := m[key+"_ref"].(string); strings.TrimSpace(ref) != "" {
				if v := os.Getenv(ref); v != "" {
					return v
				}
			}
		}
	}
	return ""
}

func configString(cfg workerCapConfig, payload map[string]any, key, def string) string {
	if v, _ := payload[key].(string); strings.TrimSpace(v) != "" {
		return v
	}
	for _, src := range []any{cfg.Overrides, cfg.Params, cfg.Defaults} {
		if m, ok := src.(map[string]any); ok {
			if v, _ := m[key].(string); strings.TrimSpace(v) != "" {
				return v
			}
		}
	}
	return def
}

func normalizeGatewayAction(action string) string {
	switch strings.TrimSpace(action) {
	case "session_list":
		return "session.list"
	case "session_create":
		return "session.create"
	case "session_destroy":
		return "session.destroy"
	case "commands_list":
		return "commands.list"
	case "command_invoke":
		return "command.invoke"
	case "send_message":
		return "message.send"
	default:
		return strings.TrimSpace(action)
	}
}

func handleOfficeGateway(p map[string]any, cfg workerCapConfig) (map[string]any, error) {
	action := normalizeGatewayAction(strFromAny(p["action"]))
	if action == "" {
		return nil, fmt.Errorf("payload.action is required")
	}

	wsURL := configString(cfg, p, "gateway_ws_url", configString(cfg, p, "ws_url", "ws://127.0.0.1:4097"))
	httpURL := configString(cfg, p, "gateway_http_url", configString(cfg, p, "http_url", "http://127.0.0.1:4098"))
	token := resolveSecretRef(cfg, p, "auth_token")
	if token == "" {
		token = os.Getenv("OFFICE_GATEWAY_TOKEN")
	}
	if token == "" {
		token = os.Getenv("GATEWAY_AUTH_TOKEN")
	}
	timeoutSec := intFromAny(p["timeout_seconds"], 30)
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	defer cancel()

	switch action {
	case "health":
		u := strings.TrimRight(httpURL, "/") + "/health"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := (&http.Client{Timeout: time.Duration(timeoutSec) * time.Second}).Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		var body any
		if err := json.Unmarshal(b, &body); err != nil {
			body = string(b)
		}
		return map[string]any{"status_code": resp.StatusCode, "body": body, "url": u}, nil

	case "ping":
		resp, err := gatewayWSRequest(ctx, wsURL, token, "ping", map[string]any{}, timeoutSec)
		if err != nil {
			return nil, err
		}
		return map[string]any{"response": resp}, nil

	case "session.list":
		payload := map[string]any{}
		if cid := strFromAny(p["client_id"]); strings.TrimSpace(cid) != "" {
			payload["client_id"] = cid
		}
		resp, err := gatewayWSRequest(ctx, wsURL, token, "session.list", payload, timeoutSec)
		if err != nil {
			return nil, err
		}
		return map[string]any{"response": resp}, nil

	case "session.create":
		title := strFromAny(p["title"])
		if strings.TrimSpace(title) == "" {
			title = "quewe-session"
		}
		payload := map[string]any{"title": title}
		if ag := strFromAny(p["agent"]); strings.TrimSpace(ag) != "" {
			payload["agent"] = ag
		} else if ag := configString(cfg, p, "default_agent", ""); strings.TrimSpace(ag) != "" {
			payload["agent"] = ag
		}
		if model, ok := p["model"].(map[string]any); ok && model != nil {
			payload["model"] = model
		}
		resp, err := gatewayWSRequest(ctx, wsURL, token, "session.create", payload, timeoutSec)
		if err != nil {
			return nil, err
		}
		return map[string]any{"response": resp}, nil

	case "session.destroy":
		sid := strFromAny(p["session_id"])
		if strings.TrimSpace(sid) == "" {
			return nil, fmt.Errorf("payload.session_id is required for session.destroy")
		}
		resp, err := gatewayWSRequest(ctx, wsURL, token, "session.destroy", map[string]any{"session_id": sid}, timeoutSec)
		if err != nil {
			return nil, err
		}
		return map[string]any{"response": resp}, nil

	case "commands.list":
		resp, err := gatewayWSRequest(ctx, wsURL, token, "commands.list", map[string]any{}, timeoutSec)
		if err != nil {
			return nil, err
		}
		return map[string]any{"response": resp}, nil

	case "command.invoke":
		name := strFromAny(p["name"])
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("payload.name is required for command.invoke")
		}
		payload := map[string]any{"name": name}
		if a := strFromAny(p["args"]); a != "" {
			payload["args"] = a
		}
		if sid := strFromAny(p["session_id"]); strings.TrimSpace(sid) != "" {
			payload["session_id"] = sid
		}
		if ag := strFromAny(p["agent"]); strings.TrimSpace(ag) != "" {
			payload["agent"] = ag
		} else if ag := configString(cfg, p, "default_agent", ""); strings.TrimSpace(ag) != "" {
			payload["agent"] = ag
		}
		if model, ok := p["model"].(map[string]any); ok && model != nil {
			payload["model"] = model
		}
		resp, err := gatewayWSRequest(ctx, wsURL, token, "command.invoke", payload, timeoutSec)
		if err != nil {
			return nil, err
		}
		return map[string]any{"response": resp}, nil

	case "message.send":
		sid := strFromAny(p["session_id"])
		if strings.TrimSpace(sid) == "" {
			return nil, fmt.Errorf("payload.session_id is required for message.send")
		}
		agent := strFromAny(p["agent"])
		if strings.TrimSpace(agent) == "" {
			agent = configString(cfg, p, "default_agent", "")
		}
		if strings.TrimSpace(agent) == "" {
			return nil, fmt.Errorf("payload.agent is required for message.send")
		}
		parts, hasParts := p["parts"].([]any)
		if !hasParts || len(parts) == 0 {
			text := strFromAny(p["text"])
			if strings.TrimSpace(text) == "" {
				return nil, fmt.Errorf("payload.text or payload.parts is required for message.send")
			}
			parts = []any{map[string]any{"type": "text", "text": text}}
		}
		payload := map[string]any{
			"session_id": sid,
			"agent":      agent,
			"parts":      parts,
		}
		if model, ok := p["model"].(map[string]any); ok && model != nil {
			payload["model"] = model
		}
		resp, err := gatewayWSRequest(ctx, wsURL, token, "message.send", payload, timeoutSec)
		if err != nil {
			return nil, err
		}
		return map[string]any{"response": resp}, nil

	default:
		return nil, fmt.Errorf("ação office.gateway não suportada: %s", action)
	}
}

func handleOfficeTelegram(p map[string]any, cfg workerCapConfig) (map[string]any, error) {
	action := strings.TrimSpace(strFromAny(p["action"]))
	if action == "" {
		action = "send_message"
	}
	if action != "send_message" {
		return nil, fmt.Errorf("ação office.telegram não suportada: %s", action)
	}
	token := resolveSecretRef(cfg, p, "bot_token")
	if token == "" {
		return nil, fmt.Errorf("telegram bot token not configured (set worker config bot_token_ref -> env var)")
	}
	chatID, ok := resolveChatID(p, cfg)
	if !ok {
		return nil, fmt.Errorf("payload.chat_id (or config default_chat_id) is required")
	}
	text := strFromAny(p["text"])
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("payload.text is required")
	}
	timeoutSec := intFromAny(p["timeout_seconds"], 30)
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	body := map[string]any{"chat_id": chatID, "text": text}
	if pm := strFromAny(p["parse_mode"]); pm != "" {
		body["parse_mode"] = pm
	} else if pm := configString(cfg, p, "parse_mode_default", ""); pm != "" {
		body["parse_mode"] = pm
	}
	if v, ok := p["disable_notification"].(bool); ok {
		body["disable_notification"] = v
	} else if m, ok := cfg.Defaults.(map[string]any); ok {
		if v, ok := m["disable_notification_default"].(bool); ok {
			body["disable_notification"] = v
		}
	}
	if v := intFromAny(p["message_thread_id"], 0); v > 0 {
		body["message_thread_id"] = v
	}
	if v := intFromAny(p["reply_to_message_id"], 0); v > 0 {
		body["reply_to_message_id"] = v
	}

	endpoint := "https://api.telegram.org/bot" + token + "/sendMessage"
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	defer cancel()
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: time.Duration(timeoutSec) * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	var tg struct {
		OK          bool           `json:"ok"`
		Description string         `json:"description"`
		ErrorCode   int            `json:"error_code"`
		Result      map[string]any `json:"result"`
	}
	if err := json.Unmarshal(data, &tg); err != nil {
		return nil, fmt.Errorf("telegram response parse error: %w", err)
	}
	if resp.StatusCode >= 400 || !tg.OK {
		if tg.Description != "" {
			return nil, fmt.Errorf("telegram error (%d): %s", tg.ErrorCode, tg.Description)
		}
		return nil, fmt.Errorf("telegram http %d", resp.StatusCode)
	}
	out := map[string]any{"ok": true, "action": "send_message", "chat_id": chatID}
	if tg.Result != nil {
		if mid, ok := tg.Result["message_id"]; ok {
			out["message_id"] = mid
		}
	}
	return out, nil
}

func resolveChatID(p map[string]any, cfg workerCapConfig) (any, bool) {
	if v, ok := p["chat_id"]; ok && v != nil {
		switch x := v.(type) {
		case string:
			if strings.TrimSpace(x) != "" {
				return x, true
			}
		case float64:
			return int64(x), true
		case int:
			return x, true
		case int64:
			return x, true
		case json.Number:
			if i, err := x.Int64(); err == nil {
				return i, true
			}
			return x.String(), true
		}
	}
	for _, src := range []any{cfg.Overrides, cfg.Params, cfg.Defaults} {
		if m, ok := src.(map[string]any); ok {
			if v, ok := m["default_chat_id"]; ok && v != nil {
				switch x := v.(type) {
				case string:
					if strings.TrimSpace(x) != "" {
						return x, true
					}
				case float64:
					return int64(x), true
				case int:
					return x, true
				case int64:
					return x, true
				}
			}
		}
	}
	return nil, false
}

func handleOfficeRaggai(p map[string]any, cfg workerCapConfig) (map[string]any, error) {
	action := strings.TrimSpace(strFromAny(p["action"]))
	if action == "" {
		return nil, fmt.Errorf("payload.action is required")
	}
	baseURL := strings.TrimRight(configString(cfg, p, "base_url", "http://127.0.0.1:3000"), "/")
	timeoutSec := intFromAny(p["timeout_seconds"], 30)
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	client := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	domain := strFromAny(p["domain"])
	if strings.TrimSpace(domain) == "" {
		domain = configString(cfg, p, "default_domain", "")
	}

	var method, path string
	var body any
	q := url.Values{}
	switch action {
	case "status":
		method, path = http.MethodGet, "/api/status"
		if domain != "" {
			q.Set("domain", domain)
		}
		if b, ok := p["all"].(bool); ok && b {
			q.Set("all", "1")
		}
	case "domains":
		method, path = http.MethodGet, "/api/domains"
	case "search":
		method, path = http.MethodPost, "/api/search"
		reqBody := map[string]any{}
		if v := strFromAny(p["query"]); v != "" {
			reqBody["query"] = v
		}
		if v, ok := p["keywords"].([]any); ok {
			reqBody["keywords"] = v
		}
		if _, ok := reqBody["query"]; !ok {
			if _, ok := reqBody["keywords"]; !ok {
				return nil, fmt.Errorf("search requires payload.query or payload.keywords")
			}
		}
		if v := intFromAny(p["limit"], 0); v > 0 {
			reqBody["limit"] = v
		}
		if v, ok := p["domains"].([]any); ok {
			reqBody["domains"] = v
		}
		body = reqBody
	case "records":
		method, path = http.MethodGet, "/api/records"
		if domain != "" {
			q.Set("domain", domain)
		}
		if v := intFromAny(p["limit"], 0); v > 0 {
			q.Set("limit", strconv.Itoa(v))
		}
		if v := intFromAny(p["offset"], 0); v > 0 {
			q.Set("offset", strconv.Itoa(v))
		}
		if v := strFromAny(p["type"]); v != "" {
			q.Set("type", v)
		}
		if v := strFromAny(p["q"]); v != "" {
			q.Set("q", v)
		}
	case "graph":
		method, path = http.MethodGet, "/api/graph"
		if domain != "" {
			q.Set("domain", domain)
		}
	case "graph.audit":
		method, path = http.MethodGet, "/api/graph/audit"
		if domain != "" {
			q.Set("domain", domain)
		}
	case "snapshot.list":
		method, path = http.MethodGet, "/api/snapshots"
	case "snapshot.create":
		method, path = http.MethodPost, "/api/snapshot"
		rb := map[string]any{}
		if v := strFromAny(p["description"]); v != "" {
			rb["description"] = v
		}
		body = rb
	case "rollback":
		method, path = http.MethodPost, "/api/rollback"
		vid := strFromAny(p["version_id"])
		if strings.TrimSpace(vid) == "" {
			return nil, fmt.Errorf("payload.version_id is required for rollback")
		}
		body = map[string]any{"versionId": vid}
	case "memorize":
		method, path = http.MethodPost, "/api/memorize"
		rawText := strFromAny(p["rawText"])
		if strings.TrimSpace(rawText) == "" {
			rawText = strFromAny(p["text"])
		}
		if strings.TrimSpace(rawText) == "" {
			return nil, fmt.Errorf("memorize requires payload.rawText or payload.text")
		}
		rb := map[string]any{"rawText": rawText}
		if domain != "" {
			rb["domain"] = domain
		}
		for _, k := range []string{"entity", "relation", "target", "type", "path", "id"} {
			if v := strFromAny(p[k]); strings.TrimSpace(v) != "" {
				rb[k] = v
			}
		}
		if meta, ok := p["meta"].(map[string]any); ok && meta != nil {
			rb["meta"] = meta
		}
		body = rb
	default:
		return nil, fmt.Errorf("ação office.raggai não suportada: %s", action)
	}

	endpoint := baseURL + path
	if len(q) > 0 {
		endpoint += "?" + q.Encode()
	}
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, endpoint, reqBody)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	var parsed any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &parsed); err != nil {
			parsed = string(data)
		}
	}
	if resp.StatusCode >= 400 {
		return map[string]any{"action": action, "status_code": resp.StatusCode, "error": parsed}, fmt.Errorf("raggai http %d", resp.StatusCode)
	}
	return map[string]any{"action": action, "data": parsed}, nil
}

func handleOfficeOpencode(p map[string]any, cfg workerCapConfig) (map[string]any, error) {
	action := strings.TrimSpace(strFromAny(p["action"]))
	if action == "" {
		return nil, fmt.Errorf("payload.action is required")
	}
	baseURL := strings.TrimRight(configString(cfg, p, "base_url", "http://127.0.0.1:4096"), "/")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:4096"
	}
	timeoutSec := intFromAny(p["timeout_seconds"], intFromAny(anyFromConfig(cfg, "timeout_seconds"), 30))
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	username := strFromAny(p["username"])
	if strings.TrimSpace(username) == "" {
		username = configString(cfg, p, "username", "opencode")
	}
	if ref := strFromAny(p["username_ref"]); strings.TrimSpace(ref) != "" {
		if v := os.Getenv(ref); v != "" {
			username = v
		}
	} else {
		for _, src := range []any{cfg.Overrides, cfg.Params, cfg.Defaults} {
			if m, ok := src.(map[string]any); ok {
				if ref, _ := m["username_ref"].(string); strings.TrimSpace(ref) != "" {
					if v := os.Getenv(ref); v != "" {
						username = v
					}
					break
				}
			}
		}
	}
	password := strFromAny(p["password"])
	if strings.TrimSpace(password) == "" {
		password = resolveSecretRef(cfg, p, "password")
	}
	if strings.TrimSpace(username) == "" {
		username = "opencode"
	}

	client := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	method, path := "", ""
	q := url.Values{}
	var body any

	switch action {
	case "health", "info":
		method, path = http.MethodGet, "/api/info"
	case "session.list":
		method, path = http.MethodGet, "/api/session"
		if v := intFromAny(p["limit"], 0); v > 0 {
			q.Set("limit", strconv.Itoa(v))
		}
	case "session.get":
		sid := strFromAny(p["session_id"])
		if strings.TrimSpace(sid) == "" {
			return nil, fmt.Errorf("payload.session_id is required for session.get")
		}
		method, path = http.MethodGet, "/api/session/"+url.PathEscape(sid)
	case "session.create":
		method, path = http.MethodPost, "/api/session"
		rb := map[string]any{}
		if v := strFromAny(p["title"]); strings.TrimSpace(v) != "" {
			rb["title"] = v
		}
		body = rb
	case "session.delete":
		sid := strFromAny(p["session_id"])
		if strings.TrimSpace(sid) == "" {
			return nil, fmt.Errorf("payload.session_id is required for session.delete")
		}
		method, path = http.MethodDelete, "/api/session/"+url.PathEscape(sid)
	case "session.messages":
		sid := strFromAny(p["session_id"])
		if strings.TrimSpace(sid) == "" {
			return nil, fmt.Errorf("payload.session_id is required for session.messages")
		}
		method, path = http.MethodGet, "/api/session/"+url.PathEscape(sid)+"/message"
		if v := intFromAny(p["limit"], 0); v > 0 {
			q.Set("limit", strconv.Itoa(v))
		}
	case "session.prompt":
		sid := strFromAny(p["session_id"])
		if strings.TrimSpace(sid) == "" {
			return nil, fmt.Errorf("payload.session_id is required for session.prompt")
		}
		method, path = http.MethodPost, "/api/session/"+url.PathEscape(sid)+"/prompt"
		rb := map[string]any{}
		if parts, ok := p["parts"].([]any); ok && len(parts) > 0 {
			rb["parts"] = parts
		} else {
			text := strFromAny(p["text"])
			if strings.TrimSpace(text) == "" {
				return nil, fmt.Errorf("payload.text or payload.parts is required for session.prompt")
			}
			rb["parts"] = []any{map[string]any{"type": "text", "text": text}}
		}
		if ag := strFromAny(p["agent"]); strings.TrimSpace(ag) != "" {
			rb["agent"] = ag
		}
		if model, ok := p["model"].(map[string]any); ok && model != nil {
			rb["model"] = model
		}
		if v, ok := p["no_reply"].(bool); ok {
			rb["noReply"] = v
		}
		body = rb
	case "session.abort":
		sid := strFromAny(p["session_id"])
		if strings.TrimSpace(sid) == "" {
			return nil, fmt.Errorf("payload.session_id is required for session.abort")
		}
		method, path = http.MethodPost, "/api/session/"+url.PathEscape(sid)+"/abort"
		body = map[string]any{}
	default:
		return nil, fmt.Errorf("ação office.opencode não suportada: %s", action)
	}

	endpoint := baseURL + path
	if len(q) > 0 {
		endpoint += "?" + q.Encode()
	}
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, endpoint, reqBody)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(password) != "" {
		auth := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		req.Header.Set("Authorization", "Basic "+auth)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	var parsed any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &parsed); err != nil {
			parsed = string(data)
		}
	}
	if resp.StatusCode >= 400 {
		return map[string]any{"action": action, "status_code": resp.StatusCode, "error": parsed, "url": endpoint}, fmt.Errorf("opencode http %d", resp.StatusCode)
	}
	return map[string]any{"action": action, "data": parsed, "status_code": resp.StatusCode, "url": endpoint}, nil
}

func anyFromConfig(cfg workerCapConfig, key string) any {
	for _, src := range []any{cfg.Overrides, cfg.Params, cfg.Defaults} {
		if m, ok := src.(map[string]any); ok {
			if v, ok := m[key]; ok {
				return v
			}
		}
	}
	return nil
}

func strFromAny(v any) string {
	s, _ := v.(string)
	return s
}

func strOr(m map[string]any, key, def string) string {
	if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func intFromAny(v any, def int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	case json.Number:
		n, err := x.Int64()
		if err == nil {
			return int(n)
		}
	}
	return def
}

func gatewayWSURL(base string) string {
	u := strings.TrimRight(strings.TrimSpace(base), "/")
	if u == "" {
		return "ws://127.0.0.1:4097/ws"
	}
	if strings.HasSuffix(u, "/ws") {
		return u
	}
	parsed, err := url.Parse(u)
	if err == nil {
		if parsed.Path == "" || parsed.Path == "/" {
			parsed.Path = "/ws"
			return parsed.String()
		}
	}
	return u + "/ws"
}

func gatewayWSRequest(ctx context.Context, wsBaseURL, token, msgType string, payload map[string]any, timeoutSec int) (map[string]any, error) {
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("auth_token é obrigatório para comunicação WS com o gateway (payload.auth_token ou env OFFICE_GATEWAY_TOKEN/GATEWAY_AUTH_TOKEN)")
	}
	dialer := websocket.Dialer{HandshakeTimeout: time.Duration(timeoutSec) * time.Second}
	conn, _, err := dialer.DialContext(ctx, gatewayWSURL(wsBaseURL), nil)
	if err != nil {
		return nil, fmt.Errorf("conectar gateway ws: %w", err)
	}
	defer conn.Close()

	_ = conn.SetWriteDeadline(time.Now().Add(time.Duration(timeoutSec) * time.Second))
	authMsg := map[string]any{"type": "auth", "id": "req-auth", "payload": map[string]any{"token": token}}
	if err := conn.WriteJSON(authMsg); err != nil {
		return nil, fmt.Errorf("enviar auth: %w", err)
	}

	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)
	for {
		_ = conn.SetReadDeadline(deadline)
		_, data, err := conn.ReadMessage()
		if err != nil {
			return nil, fmt.Errorf("ler resposta auth: %w", err)
		}
		var msg map[string]any
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		t, _ := msg["type"].(string)
		if t == "auth.ok" {
			break
		}
		if t == "auth.error" {
			return nil, fmt.Errorf("falha de autenticação no gateway: %v", msg["payload"])
		}
		if t == "error" {
			return nil, fmt.Errorf("erro do gateway: %v", msg["payload"])
		}
	}

	reqID := fmt.Sprintf("req-%d", time.Now().UnixNano())
	req := map[string]any{"type": msgType, "id": reqID, "payload": payload}
	_ = conn.SetWriteDeadline(deadline)
	if err := conn.WriteJSON(req); err != nil {
		return nil, fmt.Errorf("enviar requisição %s: %w", msgType, err)
	}

	for {
		_ = conn.SetReadDeadline(deadline)
		_, data, err := conn.ReadMessage()
		if err != nil {
			return nil, fmt.Errorf("ler resposta %s: %w", msgType, err)
		}
		var msg map[string]any
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		t, _ := msg["type"].(string)
		id, _ := msg["id"].(string)
		// correlação por request id: resposta direta à requisição
		if id == reqID {
			return msg, nil
		}
		// eventos/asks em streaming não são a resposta da requisição
		if t == "event" || t == "permission.asked" {
			continue
		}
		// respostas conhecidas (alguns fluxos podem não ecoar id)
		switch t {
		case "pong", "session.list.result", "commands.list.result", "command.result", "session.created", "session.error", "message.sent", "message.fast_reply", "permission.responded", "auth.error", "error":
			return msg, nil
		}
		// fallback: ignora ruído inesperado e segue aguardando até timeout
	}
}

func (c *workerHTTPClient) heartbeatOnce(workerID string, caps []string) {
	var resp struct {
		CancelRequested          []string `json:"cancel_requested"`
		CapabilityCatalogVersion string   `json:"capability_catalog_version"`
		SyncCapabilities         bool     `json:"sync_capabilities"`
	}
	body := map[string]any{
		"capability_catalog_version": c.localCatalogVersion(workerID),
	}
	if err := c.do("POST", "/api/v1/workers/heartbeat", body, &resp); err != nil {
		return
	}
	if resp.CapabilityCatalogVersion != "" {
		// store known catalog version after successful sync; if sync requested, try now
		if resp.SyncCapabilities {
			capsToSync := caps
			if len(capsToSync) == 0 {
				if f := loadWorkerCapFile(workerConfigPath(workerID)); len(f.Capabilities) > 0 {
					for name := range f.Capabilities {
						capsToSync = append(capsToSync, name)
					}
					sort.Strings(capsToSync)
				}
			}
			if len(capsToSync) > 0 {
				if err := c.syncCapabilities(workerID, capsToSync); err == nil {
					c.setLocalCatalogVersion(workerID, resp.CapabilityCatalogVersion)
					return
				}
				fmt.Fprintln(os.Stderr, "auto-sync capabilities falhou")
				return
			}
		}
		// if server has a version and we didn't need sync (or nothing to sync), keep in sync with server hint
		if !resp.SyncCapabilities {
			c.setLocalCatalogVersion(workerID, resp.CapabilityCatalogVersion)
		}
	}
}

func (c *workerHTTPClient) heartbeatLoop(ctx context.Context, workerID string, caps []string) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.heartbeatOnce(workerID, caps)
		}
	}
}

func (c *workerHTTPClient) register(id, hostname, version string, conc int, caps []string) error {
	return c.do("POST", "/api/v1/workers/register", map[string]any{
		"hostname": hostname, "version": version, "concurrency": conc, "capabilities": caps,
	}, nil)
}

type workerCapConfig struct {
	Version          int            `json:"version"`
	Description      string         `json:"description,omitempty"`
	Category         string         `json:"category,omitempty"`
	ExecutorType     string         `json:"executor_type,omitempty"`
	Handler          string         `json:"handler,omitempty"`
	Enabled          bool           `json:"enabled"`
	ContractSchema   any            `json:"contract_schema,omitempty"`
	ParamsSchema     any            `json:"params_schema,omitempty"`
	Defaults         any            `json:"defaults,omitempty"`
	ConfigSchema     any            `json:"config_schema,omitempty"`
	AllowedOverrides any            `json:"allowed_overrides,omitempty"`
	Params           map[string]any `json:"params,omitempty"`
	Overrides        map[string]any `json:"overrides,omitempty"`
}

type workerCapFile struct {
	WorkerID       string                     `json:"worker_id"`
	SyncedAt       string                     `json:"synced_at"`
	CatalogVersion string                     `json:"catalog_version,omitempty"`
	Capabilities   map[string]workerCapConfig `json:"capabilities"`
}

func workerConfigPath(workerID string) string {
	home, _ := os.UserHomeDir()
	dir := home + "/.config/quewe"
	_ = os.MkdirAll(dir, 0755)
	safe := strings.ReplaceAll(workerID, "/", "_")
	return dir + "/capabilities." + safe + ".json"
}

func loadWorkerCapFile(path string) workerCapFile {
	b, err := os.ReadFile(path)
	if err != nil {
		return workerCapFile{Capabilities: map[string]workerCapConfig{}}
	}
	var f workerCapFile
	if json.Unmarshal(b, &f) != nil || f.Capabilities == nil {
		return workerCapFile{Capabilities: map[string]workerCapConfig{}}
	}
	return f
}

func saveWorkerCapFile(path string, f workerCapFile) error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0644)
}

func (c *workerHTTPClient) localCatalogVersion(workerID string) string {
	f := loadWorkerCapFile(workerConfigPath(workerID))
	return f.CatalogVersion
}

func (c *workerHTTPClient) setLocalCatalogVersion(workerID, v string) {
	path := workerConfigPath(workerID)
	f := loadWorkerCapFile(path)
	if v == "" || f.CatalogVersion == v {
		return
	}
	f.CatalogVersion = v
	_ = saveWorkerCapFile(path, f)
}

func (c *workerHTTPClient) syncCapabilities(workerID string, caps []string) error {
	var out struct {
		Capabilities []struct {
			Name             string         `json:"name"`
			Version          int            `json:"version"`
			Description      string         `json:"description"`
			Category         string         `json:"category"`
			ExecutorType     string         `json:"executor_type"`
			Handler          string         `json:"handler"`
			Enabled          bool           `json:"enabled"`
			ContractSchema   any            `json:"contract_schema"`
			ParamsSchema     any            `json:"params_schema"`
			Defaults         any            `json:"defaults"`
			ConfigSchema     any            `json:"config_schema"`
			AllowedOverrides any            `json:"allowed_overrides"`
			Params           map[string]any `json:"params"`
			Overrides        map[string]any `json:"overrides"`
		} `json:"capabilities"`
	}
	if err := c.do("POST", "/api/v1/capabilities/sync", map[string]any{
		"worker_id": workerID, "capabilities": caps,
	}, &out); err != nil {
		return err
	}
	path := workerConfigPath(workerID)
	existing := loadWorkerCapFile(path)
	f := workerCapFile{WorkerID: workerID, SyncedAt: time.Now().UTC().Format(time.RFC3339), CatalogVersion: existing.CatalogVersion, Capabilities: map[string]workerCapConfig{}}
	for _, sc := range out.Capabilities {
		cfg := workerCapConfig{
			Version: sc.Version, Description: sc.Description, Category: sc.Category, ExecutorType: sc.ExecutorType,
			Handler: sc.Handler, Enabled: sc.Enabled, ContractSchema: sc.ContractSchema, ParamsSchema: sc.ParamsSchema,
			Defaults: sc.Defaults, ConfigSchema: sc.ConfigSchema, AllowedOverrides: sc.AllowedOverrides,
			Params: sc.Params, Overrides: sc.Overrides,
		}
		// preserve local overrides/params if already set (config local pode ser alterada)
		if prev, ok := existing.Capabilities[sc.Name]; ok {
			if len(prev.Overrides) > 0 {
				cfg.Overrides = prev.Overrides
			}
			if len(prev.Params) > 0 {
				cfg.Params = prev.Params
			}
		}
		f.Capabilities[sc.Name] = cfg
	}
	if err := saveWorkerCapFile(path, f); err != nil {
		return err
	}
	fmt.Println("capabilities synced:", path)
	return nil
}

func (c *workerHTTPClient) consume(caps []string, max, wait int) ([]workerMessage, error) {
	var out struct {
		Messages []workerMessage `json:"messages"`
	}
	status, err := c.doStatus("POST", "/api/v1/workers/consume", map[string]any{
		"capabilities": caps, "max": max, "wait_seconds": wait,
	}, &out)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNoContent {
		return nil, nil
	}
	return out.Messages, nil
}

func (c *workerHTTPClient) ack(execID string, gen int, result map[string]any) error {
	return c.do("POST", "/api/v1/executions/"+execID+"/ack", map[string]any{
		"lease_generation": gen,
		"result":           map[string]any{"content_type": "application/json", "inline_body": result},
	}, nil)
}

func (c *workerHTTPClient) nack(execID string, gen int, code, msg string, retryable bool) error {
	return c.do("POST", "/api/v1/executions/"+execID+"/nack", map[string]any{
		"lease_generation": gen, "error_code": code, "error_message": msg, "retryable": retryable,
	}, nil)
}

func (c *workerHTTPClient) do(method, path string, body any, out any) error {
	_, err := c.doStatus(method, path, body, out)
	return err
}

func (c *workerHTTPClient) doStatus(method, path string, body any, out any) (int, error) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, err := http.NewRequest(method, c.base+path, &buf)
	if err != nil {
		return 0, err
	}
	if c.principal != "" {
		req.Header.Set("X-Debug-Principal-Id", c.principal)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return resp.StatusCode, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func workerEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
