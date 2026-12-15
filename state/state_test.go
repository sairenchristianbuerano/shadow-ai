package state

import "testing"

func TestNew_IsEmpty(t *testing.T) {
	s := New()
	for name, tbl := range map[string]idTable{"agents": s.agents, "devices": s.devices} {
		if tbl.ids == nil || tbl.keys == nil {
			t.Errorf("%s: tables are nil", name)
		}
		if len(tbl.ids) != 0 || len(tbl.keys) != 0 {
			t.Errorf("%s: tables are not empty", name)
		}
	}
}
