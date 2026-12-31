package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// addAgentBrowser creates a program that only prints its version.
func addAgentBrowser(t *testing.T, dir, version string) {
	t.Helper()
	name, script := "agent-browser", "#!/bin/sh\necho agent-browser "+version+"\n"
	if runtime.GOOS == "windows" {
		name, script = "agent-browser.cmd", "@echo agent-browser "+version+"\r\n"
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
	for _, want := range []string{"Install Agent Terminal again", "Install Google Chrome", "npm install -g agent-browser", "Install one of"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("message for a new computer is missing %q: %s", want, got.Message)
		}
	}
	if got.OK {
		t.Error("a new computer passed")
	}

	addAgentBrowser(t, bin, "0.45.1")
	addProgram(t, bin, "claude")
	for _, dir := range []string{filepath.Dir(nativeHostManifestPath()), chromeUserDataDir()} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	program := addProgram(t, t.TempDir(), "agent-terminal")
	manifest, err := json.Marshal(map[string]string{"path": program})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, nativeHostManifestPath(), string(manifest))
	localState := filepath.Join(chromeUserDataDir(), "Local State")

	writeTestFile(t, localState, `{}`)
	if got := report(); got.OK || !strings.Contains(got.Message, "chrome://inspect/#remote-debugging") {
		t.Errorf("remote debugging off: got %+v", got)
	}

	writeTestFile(t, localState, `{"devtools":{"remote_debugging":{"user-enabled":true}}}`)
	if got := report(); !got.OK {
		t.Errorf("complete setup: got %+v", got)
	}

	for version, want := range map[string]string{
		"0.43.0":  "0.43.0 is too old",
		"0.45.0":  "0.45.0 is too old",
		"0.45.1":  "Ready.",
		"0.100.0": "Ready.",
		"1.0.0":   "Ready.",
		"?":       "does not run",
	} {
		addAgentBrowser(t, bin, version)
		if got := report(); !strings.Contains(got.Message, want) {
			t.Errorf("agent-browser %s: got %q, want %q", version, got.Message, want)
		}
	}
	addAgentBrowser(t, bin, "0.45.1")

	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	if got := report(); got.OK || !strings.Contains(got.Message, "no longer exists") {
		t.Errorf("program removed: got %+v", got)
	}
}
