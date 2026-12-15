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
