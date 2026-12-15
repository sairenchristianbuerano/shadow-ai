package feedback

import "net/url"

const (
	// Repo is the public repo where feedback issues are opened.
	Repo = "https://github.com/trustabl/shadow-ai"
	// Template is the issue form the link opens, in .github/ISSUE_TEMPLATE.
	Template = "connector-feedback.yml"

	// The field ids of the issue form that the link fills.
	FieldConnector = "connector"
	FieldVersion   = "version"
	FieldStatus    = "status"
)

// IssueURL is a link to a new feedback issue with the source, the tool's
// version and the pass's status filled in. Opening it sends nothing until the
// person submits the form. A value of the wrong shape is written "unknown".
func IssueURL(id, version, status string) string {
	r := Record{Connector: id, Version: version, Status: status}.clean()
	q := url.Values{}
	q.Set("template", Template)
	q.Set("title", "Connector feedback: "+r.Connector)
	q.Set(FieldConnector, r.Connector)
	q.Set(FieldVersion, r.Version)
	q.Set(FieldStatus, r.Status)
	return Repo + "/issues/new?" + q.Encode()
}
