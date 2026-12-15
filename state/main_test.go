package state

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// The child-process tests run this test binary again with these variables set.
const (
	childModeVar = "STATE_TEST_CHILD"
	childDirVar  = "STATE_TEST_DIR"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv(childModeVar); mode != "" {
		runChild(mode, os.Getenv(childDirVar))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runChild opens the folder and then either holds it or dies in the middle of
// a save. It prints "ready" when it is in position, then sleeps until killed.
func runChild(mode, dir string) {
	s, err := Open(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "child open failed:", err)
		os.Exit(1)
	}
	switch mode {
	case "hold":
		fmt.Println("ready")
		time.Sleep(time.Hour)
	case "crash":
		if err := s.MarkAnnounced("child"); err != nil {
			fmt.Fprintln(os.Stderr, "child mark failed:", err)
			os.Exit(1)
		}
		beforeRename = func() error {
			fmt.Println("ready")
			time.Sleep(time.Hour)
			return nil
		}
		fmt.Fprintln(os.Stderr, "child save ended:", s.Save())
		os.Exit(1)
	default:
		fmt.Fprintln(os.Stderr, "unknown child mode")
		os.Exit(1)
	}
}

// startChild runs the child and waits for its "ready" line. The child is
// killed when the test ends.
func startChild(t *testing.T, mode, dir string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), childModeVar+"="+mode, childDirVar+"="+dir)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	requireNoError(t, err)
	requireNoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	line := make(chan string, 1)
	go func() {
		text, _ := bufio.NewReader(out).ReadString('\n')
		line <- text
	}()
	select {
	case got := <-line:
		if got != "ready\n" && got != "ready\r\n" {
			t.Fatalf("child did not get ready, it said %q", got)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("child was not ready in time")
	}
	return cmd
}

// openEventually retries Open while the folder is locked. Windows may free a
// dead process's lock a moment late.
func openEventually(t *testing.T, dir string) *State {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s, err := Open(dir)
		if err == nil {
			return s
		}
		if !errors.Is(err, ErrLocked) || time.Now().After(deadline) {
			t.Fatalf("open failed: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
