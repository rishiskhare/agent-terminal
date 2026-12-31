package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// addAgentBrowser creates a program that only exits with the given code.
func addAgentBrowser(t *testing.T, dir, exitCode string) {
	t.Helper()
	name, script := "agent-browser", "#!/bin/sh\nexit "+exitCode+"\n"
	if runtime.GOOS == "windows" {
		name, script = "agent-browser.cmd", "@exit /b "+exitCode+"\r\n"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
}

func TestDoctor(t *testing.T) {
	useTempHome(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)

	report := func() doctorResult {
		t.Helper()
		checks, err := runChecks()
		if err != nil {
			t.Fatal(err)
		}
		return summarizeChecks(checks)
	}

	got := report()
	for _, want := range []string{"Install Agent Terminal again", "npm install -g agent-browser", "Install one of"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("message for a new computer is missing %q: %s", want, got.Message)
		}
	}
	if got.OK {
		t.Error("a new computer passed")
	}

	addAgentBrowser(t, bin, "0")
	addProgram(t, bin, "claude")
	if err := os.MkdirAll(filepath.Dir(nativeHostManifestPath()), 0755); err != nil {
		t.Fatal(err)
	}
	program := addProgram(t, t.TempDir(), "agent-terminal")
	manifest, err := json.Marshal(map[string]string{"path": program})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, nativeHostManifestPath(), string(manifest))
	if got := report(); !got.OK {
		t.Errorf("complete setup: got %+v", got)
	}

	addAgentBrowser(t, bin, "1")
	if got := report(); got.OK || !strings.Contains(got.Message, "does not run") {
		t.Errorf("broken agent-browser: got %+v", got)
	}
	addAgentBrowser(t, bin, "0")

	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	if got := report(); got.OK || !strings.Contains(got.Message, "no longer exists") {
		t.Errorf("program removed: got %+v", got)
	}
}
