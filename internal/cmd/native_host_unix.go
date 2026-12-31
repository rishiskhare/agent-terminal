//go:build !windows

package cmd

import "path/filepath"

// nativeHostManifestPath is a location that Chrome searches by itself.
func nativeHostManifestPath() string {
	return filepath.Join(chromeUserDataDir(), "NativeMessagingHosts", nativeHostName+".json")
}

func registerNativeHost(string) error {
	return nil
}

func unregisterNativeHost() error {
	return nil
}
