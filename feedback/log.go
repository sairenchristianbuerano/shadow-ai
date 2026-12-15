package feedback

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// header opens every feedback file.
func header(id string) string {
	return "# Trustabl Discover feedback for " + id + "\n" +
		"# This file stays on your machine. Nothing was uploaded.\n" +
		"# It says what each call was (method, path template, status, retries,\n" +
		"# pages, error codes and time), never headers, bodies, tokens, hosts or\n" +
		"# record ids. Read it before you share any of it.\n"
}

func writeHead(b *strings.Builder, id, version, system, status string) {
	b.WriteString(header(id))
	fmt.Fprintf(b, "source: %s\nversion: %s\nsystem: %s\nstatus: %s\n", id, version, system, status)
}

// WriteLog writes the feedback file for a recorded pass. system is the
// operating system and processor, such as linux/amd64.
func WriteLog(w io.Writer, r Record, system string) error {
	r = r.clean()
	var b strings.Builder
	writeHead(&b, r.Connector, r.Version, cleanSystem(system), r.Status)
	fmt.Fprintf(&b, "day: %s\n", orNone(r.Day))
	fmt.Fprintf(&b, "problem: %s\n", orNone(r.Problem))
	fmt.Fprintf(&b, "gaps: %s\n", orNone(strings.Join(r.Gaps, ", ")))
	fmt.Fprintf(&b, "duration: %s\n", millis(r.DurationMS))
	fmt.Fprintf(&b, "endpoints: %d", len(r.Endpoints))
	if r.EndpointsLeftOut > 0 {
		fmt.Fprintf(&b, " (%d more left out to keep the record small)", r.EndpointsLeftOut)
	}
	b.WriteString("\n\n")
	for _, e := range r.Endpoints {
		fmt.Fprintf(&b, "%s %s pages=%d requests=%d retries=%d", e.Method, e.Template, e.Pages, e.Requests, e.Retries)
		if len(e.Statuses) > 0 {
			keys := make([]int, 0, len(e.Statuses))
			for s := range e.Statuses {
				keys = append(keys, s)
			}
			sort.Ints(keys)
			parts := make([]string, len(keys))
			for i, s := range keys {
				parts[i] = strconv.Itoa(s) + ":" + strconv.Itoa(e.Statuses[s])
			}
			b.WriteString(" status=" + strings.Join(parts, ","))
		}
		if len(e.Codes) > 0 {
			keys := make([]string, 0, len(e.Codes))
			for c := range e.Codes {
				keys = append(keys, c)
			}
			sort.Strings(keys)
			parts := make([]string, len(keys))
			for i, c := range keys {
				parts[i] = c + ":" + strconv.Itoa(e.Codes[c])
			}
			b.WriteString(" codes=" + strings.Join(parts, ","))
		}
		b.WriteString(" duration=" + millis(e.DurationMS) + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// WriteEmpty writes the feedback file for a source with no recorded pass:
// the same head as WriteLog, then why there are no calls to show.
func WriteEmpty(w io.Writer, id, version, system, status, why string) error {
	r := Record{Connector: id, Version: version, Status: status}.clean()
	var b strings.Builder
	writeHead(&b, r.Connector, r.Version, cleanSystem(system), r.Status)
	b.WriteString("\n" + strings.TrimSpace(why) + "\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func millis(ms int64) string {
	return (time.Duration(ms) * time.Millisecond).String()
}
