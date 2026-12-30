package cmd

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	jsonparser "github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/file"

	"github.com/knadh/koanf/v2"

	"github.com/spf13/cobra"
)

var k = koanf.New(".")

var (
	maxBufferSizeBytes   = 512
	keepalivePingTimeout = 20 * time.Second
)

var configDir = filepath.Join(os.Getenv("HOME"), ".config", "agent-terminal")
var cacheDir = filepath.Join(os.Getenv("HOME"), ".cache", "agent-terminal")
var dataDir = filepath.Join(os.Getenv("HOME"), ".local", "share", "agent-terminal")
var appDir = filepath.Join(configDir, "apps")
var shimDir = filepath.Join(dataDir, "bin")

const nativeHostManifest = "com.agentterminal.native.json"

// extensionOrigin identifies the Chrome extension. Its ID is derived from the
// manifest key in extension/wxt.config.ts.
const extensionOrigin = "chrome-extension://eakooboihfgnikdhdldcmoiafgioeglm"

func NewCmdRoot(version string) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "agent-terminal",
		SilenceUsage: true,
		Short:        "An integrated terminal for your agent in your browser",
		Version:      version,
		Args:         cobra.ArbitraryArgs,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return loadConfig()
		},
	}

	cmd.Flags().SetInterspersed(true)

	cmd.AddCommand(
		NewCmdServe(),
		NewCmdInstall(),
		NewCmdDoctor(),
		NewCmdBrowserGate(),
	)

	return cmd
}

func loadConfig() error {
	confmapProvider := confmap.Provider(map[string]interface{}{
		"command": getDefaultShell(),
		"theme":   "Tomorrow Night",
		"xterm": map[string]interface{}{
			"fontSize": 13,
		},
	}, ".")
	if err := k.Load(confmapProvider, nil); err != nil {
		return fmt.Errorf("failed to load default config: %w", err)
	}

	configPath := filepath.Join(configDir, "config.json")
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		if err := os.MkdirAll(configDir, 0755); err != nil {
			return fmt.Errorf("failed to create config directory: %w", err)
		}

		configBytes, err := json.MarshalIndent(map[string]interface{}{
			"command": getDefaultShell(),
			"theme":   "Tomorrow Night",
			"xterm": map[string]interface{}{
				"fontSize": 13,
			},
		}, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal default config: %w", err)
		}

		if err := os.WriteFile(configPath, configBytes, 0644); err != nil {
			return fmt.Errorf("failed to write default config: %w", err)
		}
	}

	f := file.Provider(configPath)
	if err := k.Load(f, jsonparser.Parser()); err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	err := f.Watch(func(event interface{}, err error) {
		if err != nil {
			log.Printf("watch error: %v", err)
			return
		}

		k = koanf.New(".")
		_ = k.Load(confmapProvider, nil)
		_ = k.Load(f, jsonparser.Parser())
	})
	if err != nil {
		// Live reload is optional. The config itself is already loaded.
		log.Printf("cannot watch config file: %v", err)
	}

	return nil
}

func configPath() string {
	return filepath.Join(configDir, "config.json")
}

// writeConfigMap merges values into config.json and reloads koanf.
func writeConfigMap(updates map[string]interface{}) error {
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	current := map[string]interface{}{}
	path := configPath()
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &current)
	}

	for key, value := range updates {
		if value == nil {
			delete(current, key)
			continue
		}
		current[key] = value
	}

	out, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	out = append(out, '\n')

	if err := os.WriteFile(path, out, 0644); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	return loadConfig()
}

func readConfigMap() (map[string]interface{}, error) {
	current := map[string]interface{}{}
	data, err := os.ReadFile(configPath())
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]interface{}{
				"command": getDefaultShell(),
				"theme":   "Tomorrow Night",
			}, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, &current); err != nil {
		return nil, err
	}
	return current, nil
}

func getDefaultShell() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		switch runtime.GOOS {
		case "darwin":
			return "/bin/zsh"
		case "linux":
			return "/bin/bash"
		default:
			return "/bin/sh"
		}
	}
	return shell
}
