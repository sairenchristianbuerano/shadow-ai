package code

import (
	"reflect"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestLinkKeys(t *testing.T) {
	hex := strings.Repeat("ab", 32)
	acArn := "arn:aws:bedrock-agentcore:us-east-1:123456789012:runtime/support_agent-AbCdE12345"
	agArn := "arn:aws:bedrock:us-east-1:123456789012:agent/ABCDE12345"
	data := "image: x@sha256:" + hex + "\nagent_arn: " + acArn + ".\n" + agArn + "\narn:aws:s3:::bucket\n" +
		"arn:aws:bedrock:us-east-1:123456789012:agent/user:pass@host\n"
	got := linkKeys([]byte(data), true)
	want := []string{agArn, acArn, "image:sha256:" + hex}
	if !reflect.DeepEqual(got, sortedCopy(want)) {
		t.Fatalf("got %v want %v", got, sortedCopy(want))
	}
	for _, k := range got {
		if _, ok := schema.ParseKey(k); !ok {
			t.Errorf("%q refused by ParseKey", k)
		}
	}
}

func TestLinkKeys_NoImages(t *testing.T) {
	hex := strings.Repeat("ab", 32)
	agArn := "arn:aws:bedrock:us-east-1:123456789012:agent/ABCDE12345"
	got := linkKeys([]byte("FROM python@sha256:"+hex+"\n"+agArn+"\n"), false)
	if !reflect.DeepEqual(got, []string{agArn}) {
		t.Fatalf("got %v", got)
	}
}

func sortedCopy(s []string) []string {
	out := append([]string(nil), s...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
