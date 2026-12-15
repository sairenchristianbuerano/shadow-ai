package feedback

import (
	"strings"
	"testing"
)

func TestWriteLog(t *testing.T) {
	r := Record{Connector: "okta", Version: "1.0.0", Day: "2026-12-15", Status: "ran-with-1-retry",
		Gaps: []string{"no-public-api"}, DurationMS: 1500,
		Endpoints: []Endpoint{
			{Method: "POST", Template: "/oauth2/v1/token", Pages: 1, Requests: 1, Statuses: map[int]int{200: 1}, DurationMS: 100},
			{Method: "GET", Template: "/api/v1/apps", Pages: 3, Requests: 4, Retries: 1,
				Statuses: map[int]int{429: 1, 200: 3}, Codes: map[string]int{"E0000047": 1}, DurationMS: 1200},
		}}
	var b strings.Builder
	if err := WriteLog(&b, r, "linux/amd64"); err != nil {
		t.Fatal(err)
	}
	want := header("okta") +
		"source: okta\nversion: 1.0.0\nsystem: linux/amd64\nstatus: ran-with-1-retry\n" +
		"day: 2026-12-15\nproblem: none\ngaps: no-public-api\nduration: 1.5s\nendpoints: 2\n\n" +
		"POST /oauth2/v1/token pages=1 requests=1 retries=0 status=200:1 duration=100ms\n" +
		"GET /api/v1/apps pages=3 requests=4 retries=1 status=200:3,429:1 codes=E0000047:1 duration=1.2s\n"
	if b.String() != want {
		t.Errorf("log =\n%s\nwant\n%s", b.String(), want)
	}
}

func TestWriteLog_LeftOut(t *testing.T) {
	var b strings.Builder
	if err := WriteLog(&b, Record{Connector: "okta", Status: "ran", EndpointsLeftOut: 7}, "linux/amd64"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "endpoints: 0 (7 more left out to keep the record small)\n") {
		t.Errorf("log:\n%s", b.String())
	}
}

func TestWriteEmpty(t *testing.T) {
	var b strings.Builder
	if err := WriteEmpty(&b, "code", "dev", "windows/amd64", "local-scan", "This source makes no network call."); err != nil {
		t.Fatal(err)
	}
	want := header("code") + "source: code\nversion: dev\nsystem: windows/amd64\nstatus: local-scan\n\n" +
		"This source makes no network call.\n"
	if b.String() != want {
		t.Errorf("log =\n%s\nwant\n%s", b.String(), want)
	}
}

func TestWriteEmpty_CleansValues(t *testing.T) {
	var b strings.Builder
	if err := WriteEmpty(&b, "../x", "1 0", "linux amd64\nx", "Bad", "note"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"source: unknown\n", "version: unknown\n", "system: unknown\n", "status: unknown\n"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("log lacks %q:\n%s", want, b.String())
		}
	}
}
