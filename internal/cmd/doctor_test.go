package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

	addProgram(t, bin, "agent-browser")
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

	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	if got := report(); got.OK || !strings.Contains(got.Message, "no longer exists") {
		t.Errorf("program removed: got %+v", got)
	}
}
