package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var (
	maxBufferSizeBytes   = 512
	keepalivePingTimeout = 20 * time.Second
)

var (
	configDir = filepath.Join(userHomeDir(), ".config", "agent-terminal")
	cacheDir  = filepath.Join(userHomeDir(), ".cache", "agent-terminal")
	dataDir   = filepath.Join(userHomeDir(), ".local", "share", "agent-terminal")
)

// extensionOrigin identifies the Chrome extension. Its ID is derived from the
// manifest key in extension/wxt.config.ts.
const extensionOrigin = "chrome-extension://eakooboihfgnikdhdldcmoiafgioeglm"

func NewCmdRoot(version string) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "agent-terminal",
		SilenceUsage: true,
		Short:        "An integrated terminal for your agent in your browser",
		Version:      version,
	}

	cmd.AddCommand(
		NewCmdServe(),
		NewCmdInstall(),
		NewCmdUninstall(),
		NewCmdDoctor(),
		NewCmdLaunch(),
	)
	cmd.SetArgs(commandArgs(os.Args[1:]))

	return cmd
}

// commandArgs selects the serve command when Chrome starts this program. Chrome
// passes the extension's origin first, and on Windows also a window handle.
func commandArgs(args []string) []string {
	if len(args) > 0 && strings.HasPrefix(args[0], extensionOrigin) {
		return []string{"serve"}
	}
	return args
}

func userHomeDir() string {
	home, _ := os.UserHomeDir()
	return home
}
