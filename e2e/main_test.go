package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain lets this test binary stand in for the Analyzer: when
// E2E_FAKE_ANALYZER is 1 it answers as the Analyzer would instead of running
// the tests. Otherwise it puts the network guard in place first.
func TestMain(m *testing.M) {
	if os.Getenv("E2E_FAKE_ANALYZER") == "1" {
		os.Exit(fakeAnalyzer(os.Args[1:]))
	}
	installGuard()
	os.Exit(m.Run())
}

// fakeAnalyzer answers "version" with a version the code scan accepts, and
// "scan" with the file .fake-analyzer.json in the folder it is run in when
// there is one, else the file E2E_FAKE_ANALYZER_OUT names.
func fakeAnalyzer(args []string) int {
	if len(args) == 0 {
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Print("Trustabl 0.1.17\ncommit: 1111111\nbuilt: 2026-12-01\n")
		return 0
	case "scan":
		b, err := os.ReadFile(".fake-analyzer.json")
		if err != nil {
			b, err = os.ReadFile(os.Getenv("E2E_FAKE_ANALYZER_OUT"))
		}
		if err != nil {
			return 2
		}
		os.Stdout.Write(b)
		return 0
	}
	return 2
}

// useFakeAnalyzer points the code scan at this binary as the Analyzer, which
// prints the scan in testdata/analyzer.json. It returns the Analyzer's path.
func useFakeAnalyzer(t *testing.T) string {
	t.Helper()
	t.Setenv("E2E_FAKE_ANALYZER", "1")
	t.Setenv("E2E_FAKE_ANALYZER_OUT", filepath.Join(home, "testdata", "analyzer.json"))
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}
