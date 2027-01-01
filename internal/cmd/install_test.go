package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install writes to the user's registry")
	}
	useTempHome(t)
	bin := t.TempDir()
	// Our own terminals have the folder of agent-browser too.
	t.Setenv("PATH", bundledDir()+string(os.PathListSeparator)+bin)
	writeTestFile(t, configPath(), `{"theme":"Dracula","env":{"PATH":"/old","MINE":"1"}}`)
	oldWrapper := filepath.Join(dataDir, "bin", "agent-browser")
	if err := os.MkdirAll(filepath.Dir(oldWrapper), 0755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, oldWrapper, "")

	if err := install(); err != nil {
		t.Fatal(err)
	}

	var manifest struct {
		Name           string   `json:"name"`
		Type           string   `json:"type"`
		Path           string   `json:"path"`
		AllowedOrigins []string `json:"allowed_origins"`
	}
	if err := json.Unmarshal([]byte(readTestFile(t, nativeHostManifestPath())), &manifest); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Name != nativeHostName || manifest.Type != "stdio" || manifest.Path != self ||
		len(manifest.AllowedOrigins) != 1 || manifest.AllowedOrigins[0] != extensionOrigin+"/" {
		t.Errorf("unexpected manifest: %+v", manifest)
	}

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env["PATH"] != bin || cfg.Env["MINE"] != "1" || cfg.Theme != "Dracula" {
		t.Errorf("unexpected config: %+v", cfg)
	}
	if _, err := os.Stat(oldWrapper); !os.IsNotExist(err) {
		t.Errorf("old wrapper still exists (err %v)", err)
	}
}

func TestInstallKeepsInvalidConfig(t *testing.T) {
	useTempHome(t)
	writeTestFile(t, configPath(), `{"theme":`)

	if err := install(); err == nil {
		t.Fatal("install accepted an invalid config")
	}
	if _, err := os.Stat(nativeHostManifestPath()); !os.IsNotExist(err) {
		t.Fatalf("install changed something first (err %v)", err)
	}
}
