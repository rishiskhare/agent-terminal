package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aymanbagabas/go-pty"
)

const testBlock = managedBlockStart + "\nrules\n" + managedBlockEnd + "\n"

// useTempHome points $HOME and dataDir at a temporary folder.
func useTempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	orig := dataDir
	t.Cleanup(func() { dataDir = orig })
	dataDir = filepath.Join(home, ".local", "share", "agent-terminal")
	return home
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestEnsureWorkspaceWritesRulesOnlyInWorkspace(t *testing.T) {
	home := useTempHome(t)
	dir, err := ensureWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(dir, "CLAUDE.md")); !strings.Contains(got, "\n@AGENTS.md\n") {
		t.Fatalf("CLAUDE.md does not import AGENTS.md: %q", got)
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatalf("%s written to home folder (err %v)", name, err)
		}
	}
}

func TestEnsureWorkspaceKeepsUserText(t *testing.T) {
	useTempHome(t)
	dir, err := ensureWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "AGENTS.md")
	shipped := readTestFile(t, path)

	writeTestFile(t, path, "mine above\n"+testBlock+"mine below\n")
	if _, err := ensureWorkspace(); err != nil {
		t.Fatal(err)
	}
	if got, want := readTestFile(t, path), "mine above\n"+shipped+"mine below\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	writeTestFile(t, path, "only mine\n")
	if _, err := ensureWorkspace(); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, path); got != "only mine\n" {
		t.Fatalf("file without a managed block was changed: %q", got)
	}
}

func TestRemoveLegacyHomeBlocks(t *testing.T) {
	tests := []struct {
		name, content, want string
		deleted             bool
	}{
		{name: "only our block", content: testBlock, deleted: true},
		{name: "our block above user text", content: testBlock + "\nmine\n", want: "mine\n"},
		{name: "our block between user text", content: "a\n" + testBlock + "b\n", want: "a\nb\n"},
		{name: "no block", content: "mine\n", want: "mine\n"},
		{name: "missing end marker", content: managedBlockStart + "\nmine\n", want: managedBlockStart + "\nmine\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(useTempHome(t), "AGENTS.md")
			writeTestFile(t, path, tt.content)
			if _, err := removeLegacyHomeBlocks(); err != nil {
				t.Fatal(err)
			}
			if tt.deleted {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("file still exists (err %v)", err)
				}
				return
			}
			if got := readTestFile(t, path); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRemoveLegacyHomeBlocksWithSymlink(t *testing.T) {
	home := useTempHome(t)
	agents, claude := filepath.Join(home, "AGENTS.md"), filepath.Join(home, "CLAUDE.md")
	writeTestFile(t, agents, testBlock)
	if err := os.Symlink("AGENTS.md", claude); err != nil {
		t.Fatal(err)
	}
	if _, err := removeLegacyHomeBlocks(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{agents, claude} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%s still exists (err %v)", path, err)
		}
	}
}

func TestBuildPtyCommandWorkingDir(t *testing.T) {
	withTempAgentDirs(t)
	useTempHome(t)
	tty, err := pty.New()
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()

	explicit := t.TempDir()
	for _, tt := range []struct{ cwd, want string }{
		{"", workspaceDir()},
		{explicit, explicit},
	} {
		cmd, err := buildPtyCommand(tty, "id", "", "", nil, tt.cwd)
		if err != nil {
			t.Fatal(err)
		}
		if cmd.Dir != tt.want {
			t.Fatalf("cwd %q: got dir %q, want %q", tt.cwd, cmd.Dir, tt.want)
		}
	}
}

func TestWorkspaceRulesCoverRouting(t *testing.T) {
	useTempHome(t)
	dir, err := ensureWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	rules := readTestFile(t, filepath.Join(dir, "AGENTS.md"))
	for _, want := range []string{
		"side-panel PTY",
		"Web Search",
		"search for …",
		"AGENT_TERMINAL_BROWSER",
		"AGENT_BROWSER_SESSION",
		"close --all",
		"never inside `batch`",
		"cannot attach to your live Chrome",
		"Auto-launch failed",
		"Do not open Chrome",
		"CODEX_SANDBOX_NETWORK_DISABLED",
		"doctor --fix alone will not help",
		"codexSandboxNetwork",
		"close this Codex tab",
	} {
		if !strings.Contains(rules, want) {
			t.Errorf("workspace AGENTS.md missing %q", want)
		}
	}
}
