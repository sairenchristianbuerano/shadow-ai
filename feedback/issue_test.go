package feedback

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestIssueURL(t *testing.T) {
	got := IssueURL("okta", "1.0.0", "ran-with-1-retry")
	want := "https://github.com/trustabl/shadow-ai/issues/new?connector=okta&status=ran-with-1-retry" +
		"&template=connector-feedback.yml&title=Connector+feedback%3A+okta&version=1.0.0"
	if got != want {
		t.Errorf("IssueURL =\n%s\nwant\n%s", got, want)
	}
}

func TestIssueURL_CleansValues(t *testing.T) {
	u, err := url.Parse(IssueURL("../x", "1.0.0&labels=bug", "Bad Status"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get(FieldConnector) != "unknown" || q.Get(FieldVersion) != "unknown" || q.Get(FieldStatus) != "unknown" {
		t.Errorf("query %v", q)
	}
	if q.Has("labels") {
		t.Error("a value added a field to the link")
	}
}

// TestIssueForm_FieldIDsMatchLink reads the issue form the link opens. Every
// field the link fills must be a field id of that form.
func TestIssueForm_FieldIDsMatchLink(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", ".github", "ISSUE_TEMPLATE", Template))
	if err != nil {
		t.Fatal(err)
	}
	form := strings.ReplaceAll(string(raw), "\r\n", "\n")
	var ids []string
	for _, m := range regexp.MustCompile(`(?m)^\s+id:\s*([A-Za-z0-9_-]+)\s*$`).FindAllStringSubmatch(form, -1) {
		ids = append(ids, m[1])
	}
	u, err := url.Parse(IssueURL("okta", "1.0.0", "ran"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(u.Path, "/issues/new") || u.Query().Get("template") != Template {
		t.Errorf("the link %s does not open the form", u)
	}
	var filled []string
	for key := range u.Query() {
		if key != "template" && key != "title" {
			filled = append(filled, key)
		}
	}
	slices.Sort(filled)
	if want := []string{FieldConnector, FieldStatus, FieldVersion}; !slices.Equal(filled, want) {
		t.Errorf("the link fills %v, want %v", filled, want)
	}
	for _, key := range filled {
		if !slices.Contains(ids, key) {
			t.Errorf("the form has no field id %q (its ids: %v)", key, ids)
		}
	}
	for _, want := range []string{"name: ", "description: ", "body:"} {
		if !strings.Contains(form, want) {
			t.Errorf("the form lacks %q", want)
		}
	}
	if strings.ContainsAny(form, "\u2014\u2013\t") {
		t.Error("the form holds a dash or a tab")
	}
}
