package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
)

const defaultTheme = "Tomorrow Night"

// config holds the settings in config.json. The file may contain other keys,
// which updateConfig keeps.
type config struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	Theme   string            `json:"theme"`
	Xterm   map[string]any    `json:"xterm"` // xterm.js options
	// CodexSandboxNetwork gives Codex's sandbox network access, which it needs
	// to reach the live Chrome.
	CodexSandboxNetwork bool `json:"codexSandboxNetwork"`
}

// path returns the PATH for finding programs and for new terminals.
func (c config) path() string {
	if saved := c.Env["PATH"]; saved != "" {
		return saved
	}
	return os.Getenv("PATH")
}

func configPath() string {
	return filepath.Join(configDir, "config.json")
}

// themeFile returns the path of a theme in themeFs.
func themeFile(theme string) string {
	return path.Join("themes", theme+".json")
}

// loadConfig reads config.json and fills in defaults for missing settings.
func loadConfig() (config, error) {
	cfg := config{
		Xterm:               map[string]any{"fontSize": 13},
		CodexSandboxNetwork: true,
	}
	if err := readConfigFile(&cfg); err != nil {
		return config{}, err
	}
	if cfg.Command == "" {
		cfg.Command = defaultShell()
	}
	// The theme may be unset, or saved by a version that included more themes.
	if _, err := fs.Stat(themeFs, themeFile(cfg.Theme)); err != nil {
		cfg.Theme = defaultTheme
	}
	return cfg, nil
}

// updateConfig replaces the given top-level settings in config.json and keeps
// the rest. It merges xterm by option, because the Settings page sends only the
// options it shows.
func updateConfig(changes map[string]any) error {
	current := map[string]any{}
	if err := readConfigFile(&current); err != nil {
		return err
	}
	xterm, _ := current["xterm"].(map[string]any)
	maps.Copy(current, changes)
	if changed, ok := changes["xterm"].(map[string]any); ok && xterm != nil {
		maps.Copy(xterm, changed)
		current["xterm"] = xterm
	}

	data, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	// Only the user may read it, because env can hold API keys.
	if err := os.WriteFile(configPath(), append(data, '\n'), 0600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	// WriteFile sets the mode only when it creates the file.
	if err := os.Chmod(configPath(), 0600); err != nil {
		return fmt.Errorf("make config private: %w", err)
	}
	return nil
}

// readConfigFile decodes config.json into v. A missing file leaves v unchanged.
func readConfigFile(v any) error {
	data, err := os.ReadFile(configPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("invalid config %s: %w", configPath(), err)
	}
	return nil
}

func defaultShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	switch runtime.GOOS {
	case "darwin":
		return "/bin/zsh"
	case "linux":
		return "/bin/bash"
	case "windows":
		return "powershell.exe"
	default:
		return "/bin/sh"
	}
}
