package parts

import (
	"reflect"
	"testing"
)

func TestMergeFiles(t *testing.T) {
	a := map[string]any{"a": 1.0, "l": []any{1.0}, "m": map[string]any{"x": 1.0}}
	b := map[string]any{"a": 2.0, "l": []any{2.0}, "m": map[string]any{"y": 2.0}}
	got := MergeFiles([]map[string]any{a, b})
	want := map[string]any{"a": 2.0, "l": []any{1.0, 2.0}, "m": map[string]any{"x": 1.0, "y": 2.0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if !reflect.DeepEqual(a["l"], []any{1.0}) || len(a["m"].(map[string]any)) != 1 {
		t.Fatal("input changed")
	}
}
