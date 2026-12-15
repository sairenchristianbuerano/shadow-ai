package all_test

import (
	"reflect"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connectors/all"
	"github.com/trustabl/shadow-ai/detect"
)

func TestRegistry_Builds(t *testing.T) {
	reg, err := all.Registry()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(reg.IDs()), len(all.Connectors()); got != want {
		t.Errorf("registry holds %d connectors, the list holds %d", got, want)
	}
}

func TestRegistry_VarNamesAreUnique(t *testing.T) {
	reg, err := all.Registry()
	if err != nil {
		t.Fatal(err)
	}
	if err := detect.CheckVarNames(reg); err != nil {
		t.Error(err)
	}
}

func TestConnectors_FreshValues(t *testing.T) {
	a, b := all.Connectors(), all.Connectors()
	if len(a) != len(b) {
		t.Fatalf("two calls gave %d and %d connectors", len(a), len(b))
	}
	for i := range a {
		if sameValue(a[i], b[i]) {
			t.Errorf("connector %s is shared between two calls", a[i].Info().ID)
		}
	}
	var _ []connector.Connector = a
}

// sameValue is true when two connectors are one pointer.
func sameValue(a, b connector.Connector) bool {
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if va.Kind() != reflect.Pointer || vb.Kind() != reflect.Pointer {
		return false
	}
	return va.Pointer() == vb.Pointer()
}
