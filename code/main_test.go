package code

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestMain lets this test binary stand in for the Analyzer: when
// CODE_FAKE_ANALYZER is 1 it behaves as the fake instead of running tests.
func TestMain(m *testing.M) {
	if os.Getenv("CODE_FAKE_ANALYZER") == "1" {
		os.Exit(runFakeAnalyzer(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// runFakeAnalyzer is the fake Analyzer. It logs each call, then answers
// "version" and "scan" as the real one would.
func runFakeAnalyzer(args []string) int {
	var stdinBytes int64
	if log := os.Getenv("CODE_FAKE_LOG"); log != "" {
		n, _ := io.Copy(io.Discard, os.Stdin)
		stdinBytes = n
		f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			line := ""
			for i, a := range args {
				if i > 0 {
					line += "|"
				}
				line += a
			}
			fmt.Fprintf(f, "%s|CI=%s|TRUSTABL_TELEMETRY=%s|stdin=%d\n", line,
				os.Getenv("CI"), os.Getenv("TRUSTABL_TELEMETRY"), stdinBytes)
			f.Close()
		}
	}
	if len(args) == 0 {
		return 2
	}
	switch args[0] {
	case "version":
		v, ok := os.LookupEnv("CODE_FAKE_VERSION")
		if !ok {
			v = "Trustabl 0.1.17\ncommit: 1111111\nbuilt: 2026-12-01\n"
		}
		fmt.Print(v)
		return 0
	case "scan":
		if s := os.Getenv("CODE_FAKE_SLEEP"); s != "" {
			if d, err := time.ParseDuration(s); err == nil {
				time.Sleep(d)
			}
		}
		if p := os.Getenv("CODE_FAKE_STDOUT_FILE"); p != "" {
			if b, err := os.ReadFile(p); err == nil {
				os.Stdout.Write(b)
			}
		}
		if e := os.Getenv("CODE_FAKE_STDERR"); e != "" {
			fmt.Fprint(os.Stderr, e)
		}
		code, _ := strconv.Atoi(os.Getenv("CODE_FAKE_EXIT"))
		return code
	}
	return 2
}

// fakeAnalyzer points the environment at the fake and returns its path.
func fakeAnalyzer(t *testing.T, env map[string]string) string {
	t.Helper()
	t.Setenv("CODE_FAKE_ANALYZER", "1")
	for k, v := range env {
		t.Setenv(k, v)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}
