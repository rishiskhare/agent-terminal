package cmd

import (
	"os"
	"runtime"
	"testing"
)

func TestUninstallNativeHost(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install writes to the user's registry")
	}
	useTempHome(t)
	if err := installNativeHost(); err != nil {
		t.Fatal(err)
	}

	for _, run := range []string{"first", "second"} {
		if err := uninstallNativeHost(); err != nil {
			t.Fatalf("%s run: %v", run, err)
		}
		if _, err := os.Stat(nativeHostManifestPath()); !os.IsNotExist(err) {
			t.Fatalf("%s run: manifest still exists (err %v)", run, err)
		}
	}
}
