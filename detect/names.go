package detect

import (
	"fmt"
	"strings"

	"github.com/trustabl/shadow-ai/connector"
)

// VarName is the variable that gives one setting or credential field of a
// connector, such as TRUSTABL_OKTA_TOKEN.
func VarName(id, field string) string {
	return VarPrefix(id) + strings.ToUpper(field)
}

// CheckVarNames reports two settings or credential fields, of one connector
// or two, that map to the same variable. A setting and a credential field of
// one connector must not share a name either. Two forms of one connector may
// share a field name, because they are the same field.
func CheckVarNames(reg *connector.Registry) error {
	if reg == nil {
		return nil
	}
	owner := map[string]string{}
	for _, c := range reg.All() {
		info := c.Info()
		own := map[string]string{}
		for _, f := range info.Spec.Settings {
			own[VarName(info.ID, f.Name)] = "setting"
		}
		for _, form := range info.Spec.Credentials {
			for _, f := range form.Fields {
				v := VarName(info.ID, f.Name)
				if own[v] == "setting" {
					return fmt.Errorf("detect: the variable %s is used by a setting and a credential field of %s", v, info.ID)
				}
				own[v] = "credential"
			}
		}
		for v := range own {
			if other, ok := owner[v]; ok {
				return fmt.Errorf("detect: the variable %s is used by both %s and %s", v, other, info.ID)
			}
			owner[v] = info.ID
		}
	}
	return nil
}
