package cmd

import (
	"errors"
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// nativeHostKey is where Chrome looks for the manifest's path on Windows.
const nativeHostKey = `Software\Google\Chrome\NativeMessagingHosts\` + nativeHostName

func nativeHostManifestPath() string {
	return filepath.Join(dataDir, nativeHostName+".json")
}

func registerNativeHost(manifestPath string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, nativeHostKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("create native host registry key: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue("", manifestPath); err != nil {
		return fmt.Errorf("set native host registry key: %w", err)
	}
	return nil
}

func unregisterNativeHost() error {
	err := registry.DeleteKey(registry.CURRENT_USER, nativeHostKey)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("delete native host registry key: %w", err)
	}
	return nil
}
