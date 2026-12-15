package connector

// The kinds of account a connector was tested against.
const (
	TenantFree       = "free"
	TenantTrial      = "trial"
	TenantDeveloper  = "developer"
	TenantSelfHosted = "self-hosted"
	// TenantOwn is the project's own account, never a customer's.
	TenantOwn = "own"
)

var tenants = []string{TenantFree, TenantTrial, TenantDeveloper, TenantSelfHosted, TenantOwn}

// Tested says when a connector last ran against a real account. The zero
// value means it never has.
type Tested struct {
	// Date is the day of the live run, as YYYY-MM-DD.
	Date string
	// Tenant is the kind of account it ran against.
	Tenant string
}

// Live reports whether the connector has run against a real account.
func (t Tested) Live() bool { return t.Date != "" }

// Status is "live" or "untested".
func (t Tested) Status() string {
	if t.Live() {
		return "live"
	}
	return "untested"
}

// UntestedLabel is what an untested connector says wherever it is listed and
// whenever it runs.
const UntestedLabel = "Untested, use at your own risk"

// Describe words the status for a person: "untested", or the day of the live
// run and the kind of account, such as "live 2026-12-20, developer". It never
// names whose account it was.
func (t Tested) Describe() string {
	if !t.Live() {
		return "untested"
	}
	return "live " + t.Date + ", " + t.Tenant
}
