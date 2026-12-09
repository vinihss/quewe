package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/vinihss/quewe/services/quewe/internal/tui"
)

func main() {
	// Compatibilidade: se invocado como quewe-worker/quewe-cli (symlink/cópia), ajusta o modo.
	switch filepath.Base(os.Args[0]) {
	case "quewe-worker":
		runWorker(os.Args[1:])
		return
	case "quewe-cli":
		runCLI(os.Args[1:])
		return
	}

	if len(os.Args) < 2 {
		if err := tui.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "tui:", err)
			os.Exit(1)
		}
		return
	}

	switch os.Args[1] {
	case "server":
		if err := runServer(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "server:", err)
			os.Exit(1)
		}
	case "worker":
		runWorker(os.Args[2:])
	case "web", "panel":
		runWeb(os.Args[2:])
	case "help", "-h", "--help":
		printRootUsage()
	default:
		// raiz = CLI (quewe health, quewe tasks, ...)
		runCLI(os.Args[1:])
	}
}
