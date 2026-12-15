package detect

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOS_ListsOwnProcess(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("no process list here")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want := processKey(runtime.GOOS, filepath.Base(exe))
	procs, err := listProcesses()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range procs {
		if processKey(runtime.GOOS, p) == want {
			return
		}
	}
	t.Fatalf("own process %q not listed", want)
}

func TestOS_ListApps(t *testing.T) {
	switch runtime.GOOS {
	case "darwin", "windows", "linux":
	default:
		t.Skip("no app list here")
	}
	if _, err := listApps(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestOS_Home(t *testing.T) {
	want, _ := os.UserHomeDir()
	if got := OS().Home; got != want {
		t.Fatalf("Home = %q, want %q", got, want)
	}
}
