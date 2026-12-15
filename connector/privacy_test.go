package connector

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestPrivacy_NothingLeaks sends a planted token and record id through every
// way a request can fail and checks that no error, log line or interaction log
// line holds them, nor the server's host.
func TestPrivacy_NothingLeaks(t *testing.T) {
	token := planted()
	record := "00u" + "1abcRecordId"
	var logs bytes.Buffer
	debug := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/denied"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"` + token + `","errorSummary":"` + token + `"}`))
		case strings.HasPrefix(r.URL.Path, "/ok"):
			_, _ = w.Write([]byte(`{"echo":"` + token + `"}`))
		default:
			_, _ = w.Write([]byte(`{"echo":"` + token + `",`))
		}
	}))
	u, _ := url.Parse(srv.URL)
	host := u.Host

	c, _ := retryClient(ClientOptions{Log: debug})
	var errs []string
	send := func(path, template string) {
		_, err := c.Do(context.Background(), func() (*Request, error) {
			return &Request{
				URL:      srv.URL + path + "/" + record + "?token=" + token,
				Template: template,
				Header:   http.Header{"Authorization": {"Bearer " + token}},
			}, nil
		})
		if err != nil {
			errs = append(errs, err.Error(), ProblemOf(err).Message)
		}
	}
	send("/denied", "/denied/{id}")
	send("/denied", "")
	send("/ok", "")
	var decoded map[string]string
	resp, err := c.Do(context.Background(), func() (*Request, error) {
		return &Request{URL: srv.URL + "/bad/" + record + "?token=" + token}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.JSON(&decoded); err == nil {
		t.Fatal("the JSON should not parse")
	} else {
		errs = append(errs, err.Error())
	}
	srv.Close()
	send("/gone", "")

	var lines bytes.Buffer
	if _, err := c.Interactions().WriteTo(&lines); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(errs, "\n") + "\n" + logs.String() + "\n" + lines.String()
	for name, secret := range map[string]string{"token": token, "record id": record, "host": host, "address": "127.0.0.1"} {
		if strings.Contains(all, secret) {
			t.Errorf("the %s leaked", name)
		}
	}
	if len(errs) == 0 || logs.Len() == 0 || lines.Len() == 0 {
		t.Fatal("the checks ran on nothing")
	}
}
