package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testBlock = managedBlockStart + "\nrules\n" + managedBlockEnd + "\n"

// useTempHome keeps a test away from the user's files.
func useTempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)  // The home folder on Windows.
	t.Setenv("LOCALAPPDATA", home) // Chrome's data folder on Windows.
	origConfig, origData := configDir, dataDir
	t.Cleanup(func() { configDir, dataDir = origConfig, origData })
	configDir = filepath.Join(home, "config")
	dataDir = filepath.Join(home, "data")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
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
			if err := removeLegacyHomeBlocks(); err != nil {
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
	if err := removeLegacyHomeBlocks(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{agents, claude} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%s still exists (err %v)", path, err)
		}
	}
}
