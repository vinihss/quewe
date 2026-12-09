package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	apiclient "github.com/vinihss/quewe/services/quewe/internal/client"
)

func cliHandleTasksAdd(c *apiclient.Client) {
	if !isInteractive() {
		cliFail(fmt.Errorf("quewe tasks add requer terminal interativo (TTY)"))
	}
	r := bufio.NewReader(os.Stdin)
	fmt.Fprintln(os.Stderr, "Adicionar nova task (Ctrl+C para cancelar)")
	fmt.Fprintln(os.Stderr)

	name := promptRequired(r, "Nome da task")
	typ := promptDefault(r, "Tipo", "system.command")

	cap := selectCapability(r, c)
	if cap == "" {
		cliFail(fmt.Errorf("capability é obrigatória"))
	}

	sched := promptChoice(r, "Tipo de agendamento", []string{"once", "manual"}, "once")
	runAt := ""
	if sched == "once" {
		def := time.Now().UTC().Add(1 * time.Minute).Format(time.RFC3339)
		runAt = promptDefault(r, "Executar em (RFC3339)", def)
	}

	payload := promptDefault(r, "Payload JSON (opcional, vazio = nenhum)", "")
	timeoutStr := promptDefault(r, "Timeout segundos", "300")
	retriesStr := promptDefault(r, "Max retries", "0")
	priorityStr := promptDefault(r, "Prioridade (1-10)", "5")

	timeout, _ := strconv.Atoi(strings.TrimSpace(timeoutStr))
	if timeout <= 0 {
		timeout = 300
	}
	retries, _ := strconv.Atoi(strings.TrimSpace(retriesStr))
	if retries < 0 {
		retries = 0
	}
	priority, _ := strconv.Atoi(strings.TrimSpace(priorityStr))
	if priority <= 0 {
		priority = 5
	}

	body := map[string]any{
		"name":   name,
		"type":   typ,
		"target": map[string]any{"capability": cap},
		"execution_policy": map[string]any{
			"timeout_seconds": timeout,
			"max_retries":     retries,
			"priority":        priority,
		},
		"schedule": map[string]any{"type": sched},
	}
	if sched == "once" && runAt != "" {
		body["schedule"].(map[string]any)["run_at"] = runAt
	}
	if strings.TrimSpace(payload) != "" {
		body["payload"] = json.RawMessage([]byte(payload))
	}

	var out map[string]any
	if err := c.CreateTaskRaw(body, &out); err != nil {
		cliFail(err)
	}
	cliPrintJSON(out)
}

func isInteractive() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func promptRequired(r *bufio.Reader, label string) string {
	for {
		fmt.Fprintf(os.Stderr, "%s: ", label)
		line, _ := r.ReadString('\n')
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
		fmt.Fprintln(os.Stderr, "  valor obrigatório")
	}
}

func promptDefault(r *bufio.Reader, label, def string) string {
	if def != "" {
		fmt.Fprintf(os.Stderr, "%s [%s]: ", label, def)
	} else {
		fmt.Fprintf(os.Stderr, "%s: ", label)
	}
	line, _ := r.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func promptChoice(r *bufio.Reader, label string, choices []string, def string) string {
	fmt.Fprintf(os.Stderr, "%s (%s) [%s]: ", label, strings.Join(choices, "/"), def)
	line, _ := r.ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	if line == "" {
		return def
	}
	for _, c := range choices {
		if line == c {
			return c
		}
	}
	fmt.Fprintln(os.Stderr, "  opção inválida, usando padrão:", def)
	return def
}

func selectCapability(r *bufio.Reader, c *apiclient.Client) string {
	caps := fetchCapabilityNames(c)
	if len(caps) == 0 {
		fmt.Fprintln(os.Stderr, "Nenhuma capability encontrada na API; informe manualmente.")
		return promptRequired(r, "Capability")
	}
	sort.Strings(caps)
	fmt.Fprintln(os.Stderr, "Capabilities disponíveis:")
	for i, name := range caps {
		fmt.Fprintf(os.Stderr, "  %2d) %s\n", i+1, name)
	}
	for {
		fmt.Fprint(os.Stderr, "Selecione (número ou nome): ")
		line, _ := r.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if n, err := strconv.Atoi(line); err == nil {
			if n >= 1 && n <= len(caps) {
				return caps[n-1]
			}
			fmt.Fprintln(os.Stderr, "  número fora do intervalo")
			continue
		}
		// allow exact name or prefix match
		for _, name := range caps {
			if name == line {
				return name
			}
		}
		var matches []string
		for _, name := range caps {
			if strings.Contains(name, line) {
				matches = append(matches, name)
			}
		}
		if len(matches) == 1 {
			return matches[0]
		}
		if len(matches) > 1 {
			fmt.Fprintln(os.Stderr, "  ambíguo, correspondências:", strings.Join(matches, ", "))
			continue
		}
		fmt.Fprintln(os.Stderr, "  capability não encontrada")
	}
}

func fetchCapabilityNames(c *apiclient.Client) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	if resp, err := c.ListCapabilities(); err == nil {
		if items, ok := resp["capabilities"].([]any); ok {
			for _, it := range items {
				switch v := it.(type) {
				case string:
					add(v)
				case map[string]any:
					if n, _ := v["name"].(string); n != "" {
						add(n)
					}
				}
			}
		}
		if items, ok := resp["items"].([]any); ok {
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					if n, _ := m["name"].(string); n != "" {
						add(n)
					}
				}
			}
		}
	}
	if len(out) == 0 {
		if wout, err := c.ListWorkers(); err == nil {
			if workers, ok := wout["workers"].([]any); ok {
				for _, w := range workers {
					if wm, ok := w.(map[string]any); ok {
						if raw, ok := wm["capabilities"].([]any); ok {
							for _, v := range raw {
								if s, _ := v.(string); s != "" {
									add(s)
								}
							}
						}
					}
				}
			}
		}
	}
	return out
}
