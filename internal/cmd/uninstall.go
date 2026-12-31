package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func NewCmdUninstall() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "Disconnect this program from the Chrome extension",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := uninstallNativeHost(); err != nil {
				return err
			}
			self, err := os.Executable()
			if err != nil {
				return fmt.Errorf("find this program: %w", err)
			}
			cmd.PrintErrln("Disconnected from Chrome. To finish:")
			cmd.PrintErrln("  1. Remove Agent Terminal at chrome://extensions")
			cmd.PrintErrln("  2. Delete the program in " + filepath.Dir(self))
			cmd.PrintErrln("  3. Delete your settings in " + configDir + " and your workspace in " + dataDir)
			return nil
		},
	}
}

func uninstallNativeHost() error {
	if err := unregisterNativeHost(); err != nil {
		return err
	}
	if err := os.Remove(nativeHostManifestPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove native host manifest: %w", err)
	}
	return nil
}
