package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/aymanbagabas/go-pty"
)

// addProgram creates an executable file and returns its path.
func addProgram(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInstalledAgentsUsesGivenPath(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	addProgram(t, first, "codex")
	addProgram(t, second, "claude")
	addProgram(t, second, "other")
	t.Setenv("PATH", "")

	got := installedAgents(first + string(os.PathListSeparator) + second)
	if want := []string{"claude", "codex"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCodexGetsNetworkAccessUnlessDisabled(t *testing.T) {
	if got := agentArgs("codex", config{CodexSandboxNetwork: true}); len(got) != 2 {
		t.Errorf("got %v, want the network setting", got)
	}
	if got := agentArgs("codex", config{}); got != nil {
		t.Errorf("got %v with the setting off", got)
	}
	if got := agentArgs("claude", config{CodexSandboxNetwork: true}); got != nil {
		t.Errorf("got %v for another agent", got)
	}
}

func TestCommandArgsServesChrome(t *testing.T) {
	for _, tt := range []struct{ args, want []string }{
		{[]string{extensionOrigin + "/"}, []string{"serve"}},
		{[]string{extensionOrigin + "/", "--parent-window=0"}, []string{"serve"}},
		{[]string{"doctor"}, []string{"doctor"}},
		{[]string{}, []string{}},
	} {
		if got := commandArgs(tt.args); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%v: got %v, want %v", tt.args, got, tt.want)
		}
	}
}

func TestBuildPtyCommand(t *testing.T) {
	useTempHome(t)
	bin := t.TempDir()
	shell := addProgram(t, bin, "test-shell")
	if err := updateConfig(map[string]any{
		"command": "test-shell",
		"env":     map[string]string{"PATH": bin, "MINE": "1", "AGENT_BROWSER_SESSION": "other"},
	}); err != nil {
		t.Fatal(err)
	}
	tty, err := pty.New()
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()

	browserURL := "ws://127.0.0.1:1/browser/secret"
	cmd, err := buildPtyCommand(tty, "id", browserURL, "")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Path != shell {
		t.Errorf("got shell %q, want %q", cmd.Path, shell)
	}
	if cmd.Dir != workspaceDir() {
		t.Errorf("got dir %q, want %q", cmd.Dir, workspaceDir())
	}
	env := map[string]string{}
	for _, entry := range cmd.Env {
		key, value, _ := strings.Cut(entry, "=")
		env[key] = value
	}
	for key, want := range map[string]string{
		"PATH":                  bundledDir() + string(os.PathListSeparator) + bin,
		"MINE":                  "1",
		"AGENT_BROWSER_CDP":     browserURL,
		"AGENT_BROWSER_SESSION": "at-id",
	} {
		if env[key] != want {
			t.Errorf("got %s=%q, want %q", key, env[key], want)
		}
	}
}
