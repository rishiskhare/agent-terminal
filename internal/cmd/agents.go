package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// agents are the coding agents in the side panel's menu, in display order. Each
// name is also the agent's command.
var agents = []string{"claude", "codex", "cursor-agent", "hermes", "openclaw"}

// installedAgents returns the agents that are found on path.
func installedAgents(path string) []string {
	found := []string{}
	for _, name := range agents {
		if _, err := findExecutable(name, path); err == nil {
			found = append(found, name)
		}
	}
	return found
}

// agentArgs returns the arguments that an agent needs in the side panel.
func agentArgs(name string, cfg config) []string {
	if name == "codex" && cfg.CodexSandboxNetwork {
		// Codex's sandbox blocks the local connection to Chrome by default.
		return []string{"-c", "sandbox_workspace_write.network_access=true"}
	}
	return nil
}

// findExecutable looks for name in the folders of path. The native host needs
// this because Chrome starts it with a shorter PATH than the user's shell has.
func findExecutable(name, path string) (string, error) {
	if filepath.Base(name) != name {
		return exec.LookPath(name)
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		if found, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return found, nil
		}
	}
	return "", fmt.Errorf("%s not found on PATH", name)
}

func NewCmdLaunch() *cobra.Command {
	return &cobra.Command{
		Use:       "launch <agent>",
		Short:     "Run an agent, then the shell (internal)",
		Hidden:    true,
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		ValidArgs: agents,
		RunE: func(cmd *cobra.Command, args []string) error {
			return launch(args[0])
		},
	}
}

// launch runs an agent in the current terminal. When the agent exits, the
// user's shell takes over, so that the side-panel tab stays open.
func launch(name string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// Ctrl-C is for the agent. Catching the signal here, instead of ignoring
	// it, leaves the agent's own signal handling at its default.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)

	if err := runInTerminal(name, agentArgs(name, cfg)...); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
	}

	shell, err := exec.LookPath(cfg.Command)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" { // Windows cannot replace a running process.
		return runInTerminal(shell, cfg.Args...)
	}
	return syscall.Exec(shell, append([]string{shell}, cfg.Args...), os.Environ())
}

func runInTerminal(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// closeBrowserSession stops the agent-browser process of one terminal.
func closeBrowserSession(session string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	agentBrowser, err := findExecutable("agent-browser", cfg.path())
	if err != nil {
		return nil // Not installed, so there is nothing to stop.
	}
	// A stuck agent-browser must not keep the native host running.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, agentBrowser, "--session", session, "close")
	cmd.Env = append(os.Environ(), "PATH="+cfg.path())
	return cmd.Run()
}
