package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func runWeb(args []string) {
	if len(args) == 0 {
		printWebHelp()
		os.Exit(1)
	}
	switch args[0] {
	case "serve":
		runWebServe(args[1:])
	case "install", "service":
		runWebInstall(args[1:])
	case "start", "stop", "restart", "status", "enable", "disable":
		runWebSystemctl(args[0], args[1:])
	case "help", "-h", "--help":
		printWebHelp()
	default:
		fmt.Fprintln(os.Stderr, "unknown web subcommand:", args[0])
		printWebHelp()
		os.Exit(1)
	}
}

func printWebHelp() {
	fmt.Println(`quewe web — painel web (React)

Uso:
  quewe web serve [flags]              serve o painel (foreground)
  quewe web install [flags]            gera/instala serviço systemd do painel
  quewe web start|stop|restart|status  gerencia serviço systemd do painel

Flags (serve):
  -addr   endereço de escuta (default :8088, env QUEWE_WEB_ADDR)
  -dir    diretório com build estático/web/dist (default web/dist, env QUEWE_WEB_DIR)

Flags (install):
  -name    nome do serviço (default quewe-web)
  -user    instala como serviço de usuário (~/.config/systemd/user)
  -system  instala como serviço de sistema (default)
  -bin     caminho do binário quewe (default: executável atual)
  -dir     diretório estático (default: web/dist relativo ao cwd atual)
  -addr    endereço de escuta (default :8088)
  -print   apenas imprime a unit
  -write   escreve a unit no caminho padrão do systemd
  -enable  com -write: daemon-reload e enable --now

Flags (start/stop/restart/status):
  -name    nome do serviço (default quewe-web)
  -user    serviço de usuário`)
}

func runWebServe(args []string) {
	fs := flag.NewFlagSet("web serve", flag.ExitOnError)
	addr := fs.String("addr", workerEnv("QUEWE_WEB_ADDR", ":8088"), "listen address")
	dir := fs.String("dir", workerEnv("QUEWE_WEB_DIR", "web/dist"), "static directory")
	_ = fs.Parse(args)

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dir:", err)
		os.Exit(1)
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		fmt.Fprintln(os.Stderr, "diretório estático não encontrado:", absDir)
		fmt.Fprintln(os.Stderr, "dica: gere o build com (cd web && npm ci && npm run build) ou informe -dir")
		os.Exit(1)
	}

	indexPath := filepath.Join(absDir, "index.html")
	fsHandler := http.FileServer(http.Dir(absDir))
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// SPA fallback: if path doesn't exist as file, serve index.html
		clean := filepath.Clean(r.URL.Path)
		if clean == "/" {
			fsHandler.ServeHTTP(w, r)
			return
		}
		p := filepath.Join(absDir, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			fsHandler.ServeHTTP(w, r)
			return
		}
		if _, err := os.Stat(indexPath); err == nil {
			http.ServeFile(w, r, indexPath)
			return
		}
		fsHandler.ServeHTTP(w, r)
	})

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		fmt.Fprintf(os.Stderr, "quewe web: servindo %s em %s\n", absDir, *addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintln(os.Stderr, "web server:", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	fmt.Fprintln(os.Stderr, "quewe web: encerrado")
}

func runWebInstall(args []string) {
	fs := flag.NewFlagSet("web install", flag.ExitOnError)
	name := fs.String("name", workerEnv("QUEWE_WEB_SERVICE_NAME", "quewe-web"), "service name")
	user := fs.Bool("user", false, "install as user service")
	system := fs.Bool("system", true, "install as system service")
	bin := fs.String("bin", "", "path to quewe binary")
	dir := fs.String("dir", workerEnv("QUEWE_WEB_DIR", ""), "static directory")
	addr := fs.String("addr", workerEnv("QUEWE_WEB_ADDR", ":8088"), "listen address")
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
	if *dir == "" {
		cwd, _ := os.Getwd()
		*dir = filepath.Join(cwd, "web", "dist")
	}
	absDir, _ := filepath.Abs(*dir)
	unit := webSystemdUnit(*name, *bin, absDir, *addr)
	if !*write || *printOnly {
		fmt.Print(unit)
		if !*write {
			return
		}
	}
	path := webUnitPath(*name, *user)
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

func webSystemdUnit(name, bin, dir, addr string) string {
	return fmt.Sprintf(`[Unit]
Description=Quewe web panel (%s)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s web serve -addr %s -dir %s
Restart=always
RestartSec=2

[Install]
WantedBy=%s
`, name, bin, addr, dir, wantedBy())
}

func webUnitPath(name string, user bool) string {
	if user || os.Geteuid() != 0 {
		home, _ := os.UserHomeDir()
		return home + "/.config/systemd/user/" + name + ".service"
	}
	return "/etc/systemd/system/" + name + ".service"
}

func runWebSystemctl(action string, args []string) {
	fs := flag.NewFlagSet("web "+action, flag.ExitOnError)
	name := fs.String("name", workerEnv("QUEWE_WEB_SERVICE_NAME", "quewe-web"), "service name")
	user := fs.Bool("user", false, "user service")
	_ = fs.Parse(args)

	var cmd *exec.Cmd
	sysArgs := []string{}
	if *user || os.Geteuid() != 0 && action != "status" {
		// prefer --user when explicitly requested; for non-root default to --user only if flag set
	}
	// honor explicit -user, else if not root try user scope? safer: require -user for user services except status tries both? keep simple:
	useUser := *user
	if useUser || (os.Geteuid() != 0 && isUserUnit(*name)) {
		sysArgs = append(sysArgs, "--user")
	}
	sysArgs = append(sysArgs, action, *name)
	cmd = exec.Command("systemctl", sysArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			os.Exit(ee.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "systemctl:", err)
		os.Exit(1)
	}
}

func isUserUnit(name string) bool {
	home, _ := os.UserHomeDir()
	p := home + "/.config/systemd/user/" + name + ".service"
	_, err := os.Stat(p)
	return err == nil
}
