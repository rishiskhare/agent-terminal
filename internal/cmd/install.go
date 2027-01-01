package cmd

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

const nativeHostName = "com.agentterminal.native"

func NewCmdInstall() *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Connect this program to the Chrome extension",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := install(); err != nil {
				return err
			}
			cmd.PrintErrln("Installed. Run this again if you move this program or change your PATH.")

			checks, err := runChecks()
			if err != nil {
				return err
			}
			printChecks(cmd, checks)
			return nil
		},
	}
}

func install() error {
	// Stop before changing anything if the user's config cannot be read.
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if err := installNativeHost(); err != nil {
		return err
	}

	// Chrome starts the native host with a shorter PATH than the user's shell
	// has, so save this one for finding agents and for new terminals.
	env := map[string]string{}
	maps.Copy(env, cfg.Env)
	// Leave out the folder that path adds, which is there in our own terminals.
	dirs := slices.DeleteFunc(filepath.SplitList(os.Getenv("PATH")), func(dir string) bool {
		return dir == bundledDir()
	})
	env["PATH"] = strings.Join(dirs, string(os.PathListSeparator))
	if err := updateConfig(map[string]any{"env": env}); err != nil {
		return err
	}

	if _, err := ensureWorkspace(); err != nil {
		return err
	}
	return removeLegacyFiles()
}

// installNativeHost tells Chrome where this program is.
// See https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging
func installNativeHost() error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find this program: %w", err)
	}
	manifest, err := json.MarshalIndent(map[string]any{
		"name":            nativeHostName,
		"description":     "An integrated terminal for your agent in your browser",
		"type":            "stdio",
		"path":            self,
		"allowed_origins": []string{extensionOrigin + "/"},
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode native host manifest: %w", err)
	}

	path := nativeHostManifestPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create native host folder: %w", err)
	}
	if err := os.WriteFile(path, append(manifest, '\n'), 0644); err != nil {
		return fmt.Errorf("write native host manifest: %w", err)
	}
	return registerNativeHost(path)
}

// removeLegacyFiles removes what older versions generated.
func removeLegacyFiles() error {
	if err := os.RemoveAll(filepath.Join(dataDir, "bin")); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dataDir, "native_messaging_host")); err != nil {
		return err
	}
	return removeLegacyHomeBlocks()
}
