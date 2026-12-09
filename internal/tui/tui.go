package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	apiclient "github.com/vinihss/quewe/services/quewe/internal/client"
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	tabStyle    = lipgloss.NewStyle().Padding(0, 1)
	activeTab   = tabStyle.Bold(true).Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57"))
	inactiveTab = tabStyle.Foreground(lipgloss.Color("250"))
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
)

type view int

const (
	viewWorkers view = iota
	viewTasks
	viewCapabilities
	viewExecutions
)

type keyMap struct {
	Left, Right, Refresh, Quit, Add, Show, Run, Stop, Pause, Remove, Edit, Enter, Esc key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		Left:    key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/h", "aba anterior")),
		Right:   key.NewBinding(key.WithKeys("right", "l", "tab"), key.WithHelp("→/l", "próxima aba")),
		Refresh: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "atualizar")),
		Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "sair")),
		Add:     key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add")),
		Show:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "show")),
		Run:     key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "run/trigger")),
		Stop:    key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "stop/cancel")),
		Pause:   key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pause/resume")),
		Remove:  key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "remove")),
		Edit:    key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit")),
		Enter:   key.NewBinding(key.WithKeys("enter")),
		Esc:     key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "voltar")),
	}
}

type dataMsg struct {
	workers      []map[string]any
	tasks        []map[string]any
	executions   []map[string]any
	capabilities []map[string]any
	err          error
}

type statusMsg struct {
	text string
	err  bool
}

type tickMsg struct{}

type formMode int

const (
	formNone formMode = iota
	formTaskAdd
	formCapAdd
	formCapEdit
)

type model struct {
	client     *apiclient.Client
	view       view
	keys       keyMap
	help       help.Model
	table      table.Model
	width      int
	height     int
	workers []map[string]any
	tasks   []map[string]any
	execs   []map[string]any
	caps    []map[string]any
	status     string
	statusErr  bool
	loading    bool
	form       formMode
	formTitle  string
	formTarget string
	inputs     []textinput.Model
	focusIdx   int
	showDetail bool
	detailText string
}

func Run() error {
	baseURL := envDefault("QUEWE_URL", envDefault("TASK_SERVICE_URL", "http://localhost:8087"))
	principal := envDefault("QUEWE_PRINCIPAL", envDefault("TASK_SERVICE_PRINCIPAL", "owner-1"))
	c := apiclient.New(baseURL, principal)
	m := newModel(c)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func envDefault(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func newModel(c *apiclient.Client) model {
	cols := []table.Column{{Title: "ID", Width: 12}, {Title: "STATUS", Width: 10}, {Title: "INFO", Width: 50}}
	t := table.New(table.WithColumns(cols), table.WithFocused(true), table.WithHeight(12))
	s := table.DefaultStyles()
	s.Header = s.Header.BorderStyle(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color("240")).BorderBottom(true).Bold(true)
	s.Selected = s.Selected.Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57")).Bold(false)
	t.SetStyles(s)
	h := help.New()
	h.ShowAll = false
	return model{client: c, view: viewWorkers, keys: newKeyMap(), help: h, table: t, loading: true}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(fetchData(m.client), tick())
}

func tick() tea.Cmd {
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg { return tickMsg{} })
}

func fetchData(c *apiclient.Client) tea.Cmd {
	return func() tea.Msg {
		msg := dataMsg{}
		if w, err := c.ListWorkers(); err == nil {
			if items, ok := w["workers"].([]any); ok {
				for _, it := range items {
					if mm, ok := it.(map[string]any); ok {
						msg.workers = append(msg.workers, mm)
					}
				}
			}
		} else {
			msg.err = err
		}
		if t, err := c.ListTasks(100, ""); err == nil {
			if items, ok := t["items"].([]any); ok {
				for _, it := range items {
					if mm, ok := it.(map[string]any); ok {
						msg.tasks = append(msg.tasks, mm)
					}
				}
			}
		} else if msg.err == nil {
			msg.err = err
		}
		if e, err := c.ListExecutions(); err == nil {
			if items, ok := e["items"].([]any); ok {
				for _, it := range items {
					if mm, ok := it.(map[string]any); ok {
						msg.executions = append(msg.executions, mm)
					}
				}
			}
		}
		if caps, err := c.ListCapabilities(); err == nil {
			if items, ok := caps["capabilities"].([]any); ok {
				for _, it := range items {
					if mm, ok := it.(map[string]any); ok {
						msg.capabilities = append(msg.capabilities, mm)
					}
				}
			}
		}
		return msg
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.Width = msg.Width
		m.table.SetHeight(maxInt(8, msg.Height-12))
		return m, nil
	case tickMsg:
		return m, tea.Batch(fetchData(m.client), tick())
	case dataMsg:
		m.loading = false
		m.workers, m.tasks, m.execs, m.caps = msg.workers, msg.tasks, msg.executions, msg.capabilities
		if msg.err != nil {
			m.status = msg.err.Error()
			m.statusErr = true
		}
		m.refreshTable()
		return m, nil
	case statusMsg:
		m.status = msg.text
		m.statusErr = msg.err
		if !msg.err && (strings.Contains(msg.text, "capability criada") || strings.Contains(msg.text, "capability atualizada") || strings.Contains(msg.text, "capability removida") || strings.Contains(msg.text, "task criada")) {
			m.loading = true
			return m, fetchData(m.client)
		}
		return m, nil
	case tea.KeyMsg:
		if m.form != formNone {
			return m.updateForm(msg)
		}
		if m.showDetail {
			if key.Matches(msg, m.keys.Esc) || msg.String() == "q" || msg.String() == "enter" {
				m.showDetail = false
				return m, nil
			}
			return m, nil
		}
		switch msg.String() {
		case "1":
			m.view = viewWorkers
			m.refreshTable()
			return m, nil
		case "2":
			m.view = viewTasks
			m.refreshTable()
			return m, nil
		case "3":
			m.view = viewCapabilities
			m.refreshTable()
			return m, nil
		case "4":
			m.view = viewExecutions
			m.refreshTable()
			return m, nil
		}
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.Left):
			if m.view > 0 {
				m.view--
			} else {
				m.view = viewExecutions
			}
			m.refreshTable()
		case key.Matches(msg, m.keys.Right):
			if m.view < viewExecutions {
				m.view++
			} else {
				m.view = viewWorkers
			}
			m.refreshTable()
		case key.Matches(msg, m.keys.Refresh):
			m.loading = true
			return m, fetchData(m.client)
		case key.Matches(msg, m.keys.Add):
			if m.view == viewTasks {
				m.startAddTask()
				return m, nil
			}
			if m.view == viewCapabilities {
				m.startAddCapability()
				return m, nil
			}
		case msg.String() == "enter":
			m.showSelected()
		case key.Matches(msg, m.keys.Stop):
			m.status = "stop/cancel de execução: use API POST /api/v1/executions/{id}/cancel."
			m.statusErr = true
		case key.Matches(msg, m.keys.Run):
			return m, m.runSelectedTask()
		case key.Matches(msg, m.keys.Pause):
			m.status = "pause/resume de task: API de enable/update não disponível neste serviço."
			m.statusErr = true
		case key.Matches(msg, m.keys.Edit):
			if m.view == viewCapabilities {
				m.startEditCapability()
				return m, nil
			}
			m.status = "edit task: API de update não disponível neste serviço."
			m.statusErr = true
		case key.Matches(msg, m.keys.Remove):
			if m.view == viewCapabilities {
				return m, m.deleteSelectedCapability()
			}
			base := envDefault("QUEWE_URL", envDefault("TASK_SERVICE_URL", "http://localhost:8087"))
			m.status = "Docs da API (OpenAPI/Swagger): " + strings.TrimRight(base, "/") + "/docs"
			m.statusErr = false
		}
	}
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (m *model) setTable(cols []table.Column, rows []table.Row) {
	// Reset to avoid bubbles/table cursor/column mismatch panics on view switch.
	m.table.SetRows([]table.Row{})
	m.table.SetCursor(0)
	m.table.SetColumns(cols)
	if len(rows) == 0 {
		m.table.SetRows([]table.Row{})
		return
	}
	m.table.SetRows(rows)
	m.table.SetCursor(0)
}

func (m *model) refreshTable() {
	switch m.view {
	case viewWorkers:
		cols := []table.Column{{Title: "ID", Width: 14}, {Title: "STATUS", Width: 10}, {Title: "NOME/HOST", Width: 16}, {Title: "TYPE", Width: 8}, {Title: "CAPABILITIES", Width: 28}, {Title: "ÚLTIMA ATIVIDADE", Width: 20}}
		rows := []table.Row{}
		for _, w := range m.workers {
			id := shortStr(mapStr(w, "worker_id"), 14)
			st := mapStr(w, "status")
			host := mapStr(w, "hostname")
			typ := mapStr(w, "version")
			caps := joinAny(w["capabilities"])
			hb := fmtTime(mapStr(w, "last_heartbeat_at"))
			rows = append(rows, table.Row{id, st, host, typ, shortStr(caps, 28), hb})
		}
		m.setTable(cols, rows)
	case viewTasks:
		cols := []table.Column{{Title: "ID", Width: 14}, {Title: "NOME", Width: 18}, {Title: "TYPE", Width: 16}, {Title: "CAPABILITY", Width: 18}, {Title: "ENABLED", Width: 8}, {Title: "NEXT RUN", Width: 20}}
		rows := []table.Row{}
		for _, t := range m.tasks {
			id := shortStr(mapStr(t, "id"), 14)
			name := mapStr(t, "name")
			typ := mapStr(t, "type")
			cap := ""
			if tg, ok := t["target"].(map[string]any); ok {
				cap = mapStr(tg, "capability")
			}
			en := fmt.Sprintf("%v", t["enabled"])
			nr := "-"
			if sch, ok := t["schedule"].(map[string]any); ok {
				nr = fmtTime(mapStr(sch, "next_run_at"))
				if nr == "" {
					nr = "-"
				}
			}
			rows = append(rows, table.Row{id, name, typ, cap, en, nr})
		}
		m.setTable(cols, rows)
	case viewCapabilities:
		cols := []table.Column{{Title: "NOME", Width: 18}, {Title: "HANDLER", Width: 10}, {Title: "BUILTIN", Width: 8}, {Title: "ENABLED", Width: 8}, {Title: "VERSÃO", Width: 6}, {Title: "DESCRIÇÃO", Width: 34}}
		rows := []table.Row{}
		if len(m.caps) > 0 {
			for _, c := range m.caps {
				name := mapStr(c, "name")
				handler := mapStr(c, "handler")
				builtin := fmt.Sprintf("%v", c["builtin"])
				enabled := fmt.Sprintf("%v", c["enabled"])
				ver := fmt.Sprintf("%v", c["version"])
				desc := shortStr(mapStr(c, "description"), 34)
				rows = append(rows, table.Row{name, handler, builtin, enabled, ver, desc})
			}
		} else {
			// fallback: derived from workers
			caps := map[string]int{}
			for _, w := range m.workers {
				if arr, ok := w["capabilities"].([]any); ok {
					for _, v := range arr {
						if cs, ok := v.(string); ok { caps[cs]++ }
					}
				}
			}
			keys := make([]string, 0, len(caps))
			for k := range caps { keys = append(keys, k) }
			sortStrs(keys)
			for _, k := range keys {
				rows = append(rows, table.Row{k, "-", "-", "-", "-", fmt.Sprintf("derivada (%d workers)", caps[k])})
			}
		}
		m.setTable(cols, rows)
	case viewExecutions:
		cols := []table.Column{{Title: "ID", Width: 14}, {Title: "TASK", Width: 14}, {Title: "STATUS", Width: 12}, {Title: "WORKER", Width: 14}, {Title: "ATUALIZADO", Width: 20}}
		rows := []table.Row{}
		for _, e := range m.execs {
			rows = append(rows, table.Row{shortStr(mapStr(e, "id"), 14), shortStr(mapStr(e, "task_id"), 14), mapStr(e, "status"), shortStr(mapStr(e, "worker_id"), 14), fmtTime(mapStr(e, "updated_at"))})
		}
		m.setTable(cols, rows)
	}
}

func sortStrs(ss []string) {
	for i := 0; i < len(ss); i++ {
		for j := i + 1; j < len(ss); j++ {
			if ss[j] < ss[i] {
				ss[i], ss[j] = ss[j], ss[i]
			}
		}
	}
}
func shortStr(v string, n int) string {
	if len(v) > n && n > 1 {
		return v[:n-1] + "…"
	}
	return v
}
func mapStr(m map[string]any, k string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[k]; ok && v != nil {
		return fmt.Sprintf("%v", v)
	}
	return ""
}
func joinAny(v any) string {
	arr, ok := v.([]any)
	if !ok {
		return ""
	}
	var out []string
	for _, it := range arr {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return strings.Join(out, ",")
}
func fmtTime(v string) string {
	if v == "" || v == "<nil>" {
		return "-"
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		t, err = time.Parse(time.RFC3339, v)
	}
	if err != nil {
		if len(v) >= 19 {
			return v[:19]
		}
		return v
	}
	return t.Local().Format("02/01 15:04:05")
}

func (m model) View() string {
	if m.form != formNone {
		return m.viewForm()
	}
	if m.showDetail {
		return titleStyle.Render("Detalhes") + "\n\n" + m.detailText + "\n\n" + statusStyle.Render("esc/enter/q: voltar")
	}
	tabs := []string{"[1] Workers", "[2] Tasks", "[3] Capabilities", "[4] Executions/Logs"}
	var rendered []string
	for i, tname := range tabs {
		if view(i) == m.view {
			rendered = append(rendered, activeTab.Render(tname))
		} else {
			rendered = append(rendered, inactiveTab.Render(tname))
		}
	}
	header := titleStyle.Render("quewe") + "  " + strings.Join(rendered, " ")
	body := m.table.View()
	helpView := statusStyle.Render("1-4 abas • ←/→ navegar • r refresh • a add • enter show • x run • s stop • e edit(cap) • d remove(cap)/docs • q sair")
	st := m.status
	if m.statusErr {
		st = errStyle.Render(st)
	} else if st != "" {
		st = okStyle.Render(st)
	}
	if m.loading {
		st = statusStyle.Render("carregando...")
	}
	return header + "\n\n" + body + "\n\n" + helpView + "\n" + st
}

func (m *model) startForm(mode formMode, title, target string, labels, placeholders, values []string) {
	m.form = mode
	m.formTitle = title
	m.formTarget = target
	m.inputs = make([]textinput.Model, len(labels))
	for i := range m.inputs {
		ti := textinput.New()
		if i < len(placeholders) { ti.Placeholder = placeholders[i] }
		ti.Prompt = labels[i] + ": "
		ti.CharLimit = 256
		if i < len(values) { ti.SetValue(values[i]) }
		m.inputs[i] = ti
	}
	if len(m.inputs) > 0 {
		m.inputs[0].Focus()
	}
	m.focusIdx = 0
}

func (m *model) startAddTask() {
	m.startForm(formTaskAdd, "Nova Task", "", 
		[]string{"nome", "tipo", "capability", "run_at (RFC3339, vazio=agora+1m)", "payload json (opcional)"},
		[]string{"minha-task", "system.command", "system.command", "", `{"command":"echo hello"}`},
		nil)
}

func (m *model) startAddCapability() {
	m.startForm(formCapAdd, "Nova Capability", "",
		[]string{"nome (ex: echo)", "descrição", "handler (echo|alert|curl|bash|custom|office.gateway)", "categoria"},
		[]string{"minha-capability", "Descrição da capability", "echo", "util"},
		nil)
}

func (m *model) startEditCapability() {
	idx := m.table.Cursor()
	if idx < 0 || idx >= len(m.caps) {
		m.status = "selecione uma capability para editar"
		m.statusErr = true
		return
	}
	cap := m.caps[idx]
	name := mapStr(cap, "name")
	desc := mapStr(cap, "description")
	handler := mapStr(cap, "handler")
	category := mapStr(cap, "category")
	enabled := fmt.Sprintf("%v", cap["enabled"])
	m.startForm(formCapEdit, "Editar Capability: "+name, name,
		[]string{"descrição", "handler", "categoria", "enabled (true/false)"},
		[]string{"Descrição", "handler", "categoria", "true"},
		[]string{desc, handler, category, enabled})
}

func (m model) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.form = formNone
		return m, nil
	case "tab", "down":
		m.inputs[m.focusIdx].Blur()
		m.focusIdx = (m.focusIdx + 1) % len(m.inputs)
		m.inputs[m.focusIdx].Focus()
		return m, nil
	case "shift+tab", "up":
		m.inputs[m.focusIdx].Blur()
		m.focusIdx = (m.focusIdx - 1 + len(m.inputs)) % len(m.inputs)
		m.inputs[m.focusIdx].Focus()
		return m, nil
	case "enter":
		if m.focusIdx == len(m.inputs)-1 {
			return m, m.submitForm()
		}
		m.inputs[m.focusIdx].Blur()
		m.focusIdx++
		m.inputs[m.focusIdx].Focus()
		return m, nil
	case "ctrl+s":
		return m, m.submitForm()
	}
	var cmd tea.Cmd
	m.inputs[m.focusIdx], cmd = m.inputs[m.focusIdx].Update(msg)
	return m, cmd
}

func (m model) viewForm() string {
	b := &strings.Builder{}
	b.WriteString(titleStyle.Render(m.formTitle) + "\n\n")
	for i := range m.inputs {
		b.WriteString(m.inputs[i].View() + "\n")
	}
	b.WriteString("\n" + statusStyle.Render("tab/↑↓ navega • enter avança/submete (último) • ctrl+s submete • esc cancela"))
	if m.status != "" {
		b.WriteString("\n" + m.status)
	}
	return b.String()
}

func (m *model) submitForm() tea.Cmd {
	switch m.form {
	case formTaskAdd:
		return m.submitAddTask()
	case formCapAdd:
		return m.submitAddCapability()
	case formCapEdit:
		return m.submitEditCapability()
	}
	m.form = formNone
	return nil
}

func (m *model) submitAddTask() tea.Cmd {
	name := strings.TrimSpace(m.inputs[0].Value())
	typ := strings.TrimSpace(m.inputs[1].Value())
	cap := strings.TrimSpace(m.inputs[2].Value())
	runAt := strings.TrimSpace(m.inputs[3].Value())
	if runAt == "" {
		runAt = time.Now().UTC().Add(1 * time.Minute).Format(time.RFC3339)
	}
	payload := strings.TrimSpace(m.inputs[4].Value())
	m.form = formNone
	c := m.client
	return func() tea.Msg {
		_, err := c.CreateTask(name, typ, cap, "once", runAt)
		if err != nil {
			return statusMsg{text: "erro: " + err.Error(), err: true}
		}
		msg := "task criada: " + name
		if payload != "" { msg = "task criada (payload não enviado pelo TUI; use API/curl para payload): " + name }
		return statusMsg{text: msg, err: false}
	}
}

func (m *model) submitAddCapability() tea.Cmd {
	name := strings.TrimSpace(m.inputs[0].Value())
	desc := strings.TrimSpace(m.inputs[1].Value())
	handler := strings.TrimSpace(m.inputs[2].Value())
	category := strings.TrimSpace(m.inputs[3].Value())
	m.form = formNone
	c := m.client
	return func() tea.Msg {
		body := map[string]any{"name": name, "executor_type": "template"}
		if desc != "" { body["description"] = desc }
		if handler != "" { body["handler"] = handler }
		if category != "" { body["category"] = category }
		_, err := c.CreateCapability(body)
		if err != nil {
			return statusMsg{text: "erro ao criar capability: " + err.Error(), err: true}
		}
		return statusMsg{text: "capability criada: " + name, err: false}
	}
}

func (m *model) submitEditCapability() tea.Cmd {
	name := m.formTarget
	desc := strings.TrimSpace(m.inputs[0].Value())
	handler := strings.TrimSpace(m.inputs[1].Value())
	category := strings.TrimSpace(m.inputs[2].Value())
	enabledStr := strings.TrimSpace(strings.ToLower(m.inputs[3].Value()))
	m.form = formNone
	c := m.client
	return func() tea.Msg {
		body := map[string]any{}
		if desc != "" { body["description"] = desc }
		if handler != "" { body["handler"] = handler }
		if category != "" { body["category"] = category }
		if enabledStr == "true" || enabledStr == "false" {
			body["enabled"] = enabledStr == "true"
		}
		_, err := c.UpdateCapability(name, body)
		if err != nil {
			return statusMsg{text: "erro ao atualizar capability: " + err.Error(), err: true}
		}
		return statusMsg{text: "capability atualizada: " + name, err: false}
	}
}

func (m *model) deleteSelectedCapability() tea.Cmd {
	if m.view != viewCapabilities {
		return nil
	}
	idx := m.table.Cursor()
	if idx < 0 || idx >= len(m.caps) {
		return func() tea.Msg { return statusMsg{text: "selecione uma capability para remover", err: true} }
	}
	name := mapStr(m.caps[idx], "name")
	builtin, _ := m.caps[idx]["builtin"].(bool)
	if builtin {
		return func() tea.Msg { return statusMsg{text: "capability builtin não pode ser removida: " + name, err: true} }
	}
	c := m.client
	return func() tea.Msg {
		if err := c.DeleteCapability(name); err != nil {
			return statusMsg{text: "erro ao remover capability: " + err.Error(), err: true}
		}
		return statusMsg{text: "capability removida: " + name, err: false}
	}
}

func (m *model) showSelected() {
	idx := m.table.Cursor()
	switch m.view {
	case viewWorkers:
		if idx >= 0 && idx < len(m.workers) {
			m.detailText = pretty(m.workers[idx])
			m.showDetail = true
		}
	case viewTasks:
		if idx >= 0 && idx < len(m.tasks) {
			m.detailText = pretty(m.tasks[idx])
			m.showDetail = true
		}
	case viewCapabilities:
		if idx >= 0 && idx < len(m.caps) {
			m.detailText = pretty(m.caps[idx])
			m.showDetail = true
		} else {
			rows := m.table.Rows()
			if idx >= 0 && idx < len(rows) {
				cap := rows[idx][0]
				m.detailText = "Capability: " + cap + "\n\n(derivada de workers; catálogo indisponível)"
				m.showDetail = true
			}
		}
	case viewExecutions:
		if idx >= 0 && idx < len(m.execs) {
			m.detailText = pretty(m.execs[idx])
			m.showDetail = true
		}
	}
}

func pretty(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func (m *model) runSelectedTask() tea.Cmd {
	if m.view != viewTasks {
		return func() tea.Msg { return statusMsg{text: "selecione uma task para rodar (aba Tasks)", err: true} }
	}
	idx := m.table.Cursor()
	if idx < 0 || idx >= len(m.tasks) {
		return nil
	}
	t := m.tasks[idx]
	name := mapStr(t, "name")
	typ := mapStr(t, "type")
	cap := ""
	if tg, ok := t["target"].(map[string]any); ok {
		cap = mapStr(tg, "capability")
	}
	c := m.client
	runAt := time.Now().UTC().Add(5 * time.Second).Format(time.RFC3339)
	return func() tea.Msg {
		_, err := c.CreateTask(name+"-run", typ, cap, "once", runAt)
		if err != nil {
			return statusMsg{text: "run (disparo): " + err.Error(), err: true}
		}
		return statusMsg{text: "disparo solicitado (task once criada para execução): " + name, err: false}
	}
}
