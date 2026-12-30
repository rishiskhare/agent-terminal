package cmd

import (
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
)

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
