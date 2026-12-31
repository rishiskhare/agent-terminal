//go:build !windows

package cmd

import (
	"path/filepath"
	"runtime"
)

// nativeHostManifestPath is a location that Chrome searches by itself.
// See https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging#native-messaging-host-location
func nativeHostManifestPath() string {
	chromeDir := filepath.Join(userHomeDir(), ".config", "google-chrome")
	if runtime.GOOS == "darwin" {
		chromeDir = filepath.Join(userHomeDir(), "Library", "Application Support", "Google", "Chrome")
	}
	return filepath.Join(chromeDir, "NativeMessagingHosts", nativeHostName+".json")
}

func registerNativeHost(string) error {
	return nil
}

func unregisterNativeHost() error {
	return nil
}
