package cli

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/spf13/cobra"

	"github.com/trustabl/shadow-ai/endpoint"
	"github.com/trustabl/shadow-ai/report"
	"github.com/trustabl/shadow-ai/schema"
)

// maxReportFile is the largest report file push reads.
const maxReportFile = 256 << 20

const collectorRule = "--collector must be lowercase letters, digits and hyphens, " +
	"starting with a letter, at most 63 characters"

func newPushCommand(now func() time.Time) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "push FILE --to URL",
		Short: "Send a report file to a Trustabl Console",
		Long: "Send a report file to a Trustabl Console.\n\n" +
			"The collector token is read from " + report.TokenVariable + " and never\n" +
			"printed. The report goes in schema version 1, in parts of at most 1,000\n" +
			"observations and 2 MiB. Anything version 1 cannot hold is left out, and what\n" +
			"was left out or refused by the Console is listed on stderr. On success one\n" +
			"line goes to stdout.\n\n" +
			"Exit codes: 0 the Console took the report, 2 bad usage or a file that is not\n" +
			"a report, 6 the push failed.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPush(cmd, args[0], now)
		},
	}
	f := cmd.Flags()
	f.String("to", "", "address of the Trustabl Console, a `URL` such as https://console.example.com")
	f.String("collector", "", "send under collector `NAME` instead of the report's")
	return cmd
}

func runPush(cmd *cobra.Command, file string, now func() time.Time) error {
	f := cmd.Flags()
	to, _ := f.GetString("to")
	collector, _ := f.GetString("collector")
	if strings.TrimSpace(to) == "" {
		return usageError("push needs --to, the address of the Trustabl Console")
	}
	target, err := checkPush("--to", to)
	if err != nil {
		return err
	}
	if f.Changed("collector") {
		if err := checkCollector(collector); err != nil {
			return err
		}
	}
	r, err := readReportFile(file)
	if err != nil {
		return err
	}
	line, err := sendReport(cmd, r, target, collector, now())
	if err != nil {
		return &exitError{code: ExitPushFailed, msg: err.Error()}
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), line)
	return err
}

// pushTarget is where a push goes and the token it sends.
type pushTarget struct {
	url, token string
	// sleep waits between tries. Nil waits on the clock.
	sleep func(ctx context.Context, d time.Duration) error
}

// checkPush checks the Console address given with flag, and the token, so a
// bad one stops a command before it reads anything.
func checkPush(flag, address string) (pushTarget, error) {
	u, err := report.PushURL(address)
	if err != nil {
		return pushTarget{}, usageError("%s: %v", flag, err)
	}
	token, err := report.CheckToken(os.Getenv(report.TokenVariable))
	if err != nil {
		return pushTarget{}, usageError("%v", err)
	}
	return pushTarget{url: u, token: token}, nil
}

// checkCollector checks a --collector name against the schema.
func checkCollector(name string) error {
	if !schema.ValidCollector(name) {
		return usageError(collectorRule)
	}
	return nil
}

// sendReport pushes r, under collector when it is set, and writes what was
// left out and what the Console refused on stderr. It returns the line that
// says the Console took the report.
func sendReport(cmd *cobra.Command, r *schema.Report, t pushTarget, collector string, now time.Time) (string, error) {
	res, err := report.Push(cmd.Context(), r, report.PushOptions{
		URL: t.url, Token: t.token, Collector: collector,
		MachineGaps: endpoint.CollectorGaps(),
		UserAgent:   "trustabl-discover/" + toolVersion(),
		Now:         now,
		Sleep:       t.sleep,
	})
	report.WritePushNotes(cmd.ErrOrStderr(), res)
	if err != nil {
		return "", err
	}
	return report.PushLine(res), nil
}

// readReportFile reads a report a run wrote, in schema version 1 or 2. It
// takes UTF-8, with or without a byte order mark, and UTF-16 with one, which
// is what Windows PowerShell's > writes.
func readReportFile(path string) (*schema.Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, usageError("could not read the report: %v", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxReportFile+1))
	if err != nil {
		return nil, usageError("could not read the report: %v", err)
	}
	if len(data) > maxReportFile {
		return nil, usageError("the report is larger than %d MiB", maxReportFile>>20)
	}
	notReport := usageError("the file is not a Trustabl Discover report")
	data, ok := utf8Text(data)
	if !ok {
		return nil, notReport
	}
	var r schema.Report
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&r); err != nil {
		return nil, notReport
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, notReport
	}
	if r.SchemaVersion != schema.Version1 && r.SchemaVersion != schema.Version2 {
		return nil, notReport
	}
	return &r, nil
}

// utf8Text returns data as UTF-8 with no byte order mark.
func utf8Text(data []byte) ([]byte, bool) {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		return data[3:], true
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return utf16Text(data[2:], binary.LittleEndian)
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return utf16Text(data[2:], binary.BigEndian)
	}
	return data, true
}

func utf16Text(data []byte, order binary.ByteOrder) ([]byte, bool) {
	if len(data)%2 != 0 {
		return nil, false
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[2*i:])
	}
	return []byte(string(utf16.Decode(units))), true
}

// toolVersion is this build's version in the form the schema takes.
func toolVersion() string {
	if v := currentBuildInfo().Version; toolVersionShape.MatchString(v) {
		return v
	}
	return fallbackToolVersion
}
