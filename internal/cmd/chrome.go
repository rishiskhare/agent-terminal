package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

// chromeUserDataDir returns Google Chrome's default data folder.
// See https://chromium.googlesource.com/chromium/src/+/main/docs/user_data_dir.md
func chromeUserDataDir() string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(userHomeDir(), "Library", "Application Support", "Google", "Chrome")
	case "windows":
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "User Data")
	default:
		return filepath.Join(userHomeDir(), ".config", "google-chrome")
	}
}

// remoteDebuggingEnabled reports the switch at chrome://inspect/#remote-debugging.
func remoteDebuggingEnabled() (bool, error) {
	data, err := os.ReadFile(filepath.Join(chromeUserDataDir(), "Local State"))
	if err != nil {
		return false, err
	}
	var state struct {
		Devtools struct {
			RemoteDebugging struct {
				UserEnabled bool `json:"user-enabled"`
			} `json:"remote_debugging"`
		} `json:"devtools"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return false, err
	}
	return state.Devtools.RemoteDebugging.UserEnabled, nil
}
