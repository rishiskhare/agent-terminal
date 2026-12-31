package cmd

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

func nativeHostManifestPath() string {
	return filepath.Join(dataDir, nativeHostName+".json")
}

// registerNativeHost saves the manifest's path in the registry, where Chrome
// looks for it on Windows.
func registerNativeHost(manifestPath string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Google\Chrome\NativeMessagingHosts\`+nativeHostName, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("create native host registry key: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue("", manifestPath); err != nil {
		return fmt.Errorf("set native host registry key: %w", err)
	}
	return nil
}
