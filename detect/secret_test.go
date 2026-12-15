package detect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestSecret_NeverPrints(t *testing.T) {
	planted := "tok-" + strconv.Itoa(os.Getpid())
	s := Secret{"token": planted}
	type holder struct {
		Credential Secret
	}
	var outs []string
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
		outs = append(outs, fmt.Sprintf(verb, s), fmt.Sprintf(verb, holder{s}))
	}
	var tb, jb bytes.Buffer
	slog.New(slog.NewTextHandler(&tb, nil)).Info("x", "credential", s)
	slog.New(slog.NewJSONHandler(&jb, nil)).Info("x", "credential", s)
	outs = append(outs, tb.String(), jb.String())
	b, err := json.Marshal(holder{s})
	if err != nil {
		t.Fatal(err)
	}
	outs = append(outs, string(b))
	for i, o := range outs {
		if strings.Contains(o, planted) {
			t.Errorf("output %d holds the secret", i)
		}
		if !strings.Contains(o, "[hidden]") {
			t.Errorf("output %d has no [hidden]: %q", i, o)
		}
	}
}

func TestSecret_Clone(t *testing.T) {
	s := Secret{"a": "1"}
	c := s.Clone()
	c["a"] = "2"
	if s["a"] != "1" {
		t.Error("clone shares the map")
	}
}
