package cmd

import (
	"encoding/json"
	"os"
	"reflect"
	"runtime"
	"testing"
)

func TestLoadConfigDefaultsWithoutFile(t *testing.T) {
	useTempHome(t)
	t.Setenv("SHELL", "/bin/test-shell")

	got, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	want := config{
		Command:             "/bin/test-shell",
		Theme:               "Tomorrow Night",
		Xterm:               map[string]any{"fontSize": 13},
		CodexSandboxNetwork: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, err := os.Stat(configPath()); !os.IsNotExist(err) {
		t.Fatalf("loading created config.json (err %v)", err)
	}
}

func TestXtermConfigUsesChosenTheme(t *testing.T) {
	useTempHome(t)
	// Older versions of doctor wrote themeDark, which overrode the chosen theme.
	writeTestFile(t, configPath(), `{"theme":"Dracula","themeDark":"Tomorrow Night"}`)

	got, err := xtermConfig()
	if err != nil {
		t.Fatal(err)
	}
	want, err := themeFs.ReadFile("themes/Dracula.json")
	if err != nil {
		t.Fatal(err)
	}
	if theme := got["theme"].(json.RawMessage); string(theme) != string(want) {
		t.Fatalf("got theme %s, want Dracula", theme)
	}
}

func TestLoadConfigReplacesUnknownTheme(t *testing.T) {
	useTempHome(t)
	writeTestFile(t, configPath(), `{"theme":"Removed Theme"}`)

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != defaultTheme {
		t.Fatalf("got theme %q, want %q", cfg.Theme, defaultTheme)
	}
	if _, err := xtermConfig(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateConfigKeepsOtherSettings(t *testing.T) {
	useTempHome(t)
	writeTestFile(t, configPath(), `{"custom":true,"env":{"OLD":"1"},"xterm":{"fontSize":13,"scrollback":9999}}`)

	if err := updateConfig(map[string]any{
		"theme": "Dracula",
		"env":   map[string]any{"NEW": "2"},
		"xterm": map[string]any{"fontSize": 16},
	}); err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal([]byte(readTestFile(t, configPath())), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"custom": true,
		"theme":  "Dracula",
		"env":    map[string]any{"NEW": "2"}, // Settings shows every variable, so it can remove one.
		"xterm":  map[string]any{"fontSize": 16.0, "scrollback": 9999.0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	info, err := os.Stat(configPath())
	if err != nil {
		t.Fatal(err)
	}
	// Windows does not use these modes.
	if mode := info.Mode().Perm(); runtime.GOOS != "windows" && mode != 0600 {
		t.Errorf("got mode %o, want 600", mode)
	}
}

func TestInvalidConfigIsReportedAndKept(t *testing.T) {
	useTempHome(t)
	const typo = `{"command":"/bin/zsh",}`
	writeTestFile(t, configPath(), typo)

	if _, err := loadConfig(); err == nil {
		t.Error("loadConfig accepted invalid JSON")
	}
	if err := updateConfig(map[string]any{"theme": "Dracula"}); err == nil {
		t.Error("updateConfig accepted invalid JSON")
	}
	if got := readTestFile(t, configPath()); got != typo {
		t.Errorf("config.json changed to %q", got)
	}
}
