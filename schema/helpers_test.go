package schema

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func msg(args []any) string {
	if len(args) == 0 {
		return ""
	}
	if f, ok := args[0].(string); ok {
		return ": " + fmt.Sprintf(f, args[1:]...)
	}
	return ""
}

func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Map, reflect.String, reflect.Array, reflect.Chan:
		return rv.Len() == 0
	case reflect.Ptr, reflect.Interface:
		return rv.IsNil() || isEmpty(rv.Elem().Interface())
	}
	return rv.IsZero()
}

func isNil(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func, reflect.Chan:
		return rv.IsNil()
	}
	return false
}

func lenOf(v any) (int, bool) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Map, reflect.String, reflect.Array, reflect.Chan:
		return rv.Len(), true
	}
	return 0, false
}

func contains(container, item any) bool {
	if s, ok := container.(string); ok {
		sub, _ := item.(string)
		return strings.Contains(s, sub)
	}
	rv := reflect.ValueOf(container)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if reflect.DeepEqual(rv.Index(i).Interface(), item) {
				return true
			}
		}
	case reflect.Map:
		for _, k := range rv.MapKeys() {
			if reflect.DeepEqual(k.Interface(), item) {
				return true
			}
		}
	}
	return false
}

func assertEqual(t *testing.T, expected, actual any, m ...any) bool {
	t.Helper()
	if !reflect.DeepEqual(expected, actual) {
		t.Errorf("not equal%s\nexpected: %#v\nactual:   %#v", msg(m), expected, actual)
		return false
	}
	return true
}

func assertNotEqual(t *testing.T, notExpected, actual any, m ...any) bool {
	t.Helper()
	if reflect.DeepEqual(notExpected, actual) {
		t.Errorf("should not be equal%s\nvalue: %#v", msg(m), actual)
		return false
	}
	return true
}

func assertTrue(t *testing.T, v bool, m ...any) bool {
	t.Helper()
	if !v {
		t.Errorf("expected true%s", msg(m))
	}
	return v
}

func assertFalse(t *testing.T, v bool, m ...any) bool {
	t.Helper()
	if v {
		t.Errorf("expected false%s", msg(m))
	}
	return !v
}

func assertNil(t *testing.T, v any, m ...any) bool {
	t.Helper()
	if !isNil(v) {
		t.Errorf("expected nil%s\nactual: %#v", msg(m), v)
		return false
	}
	return true
}

func assertEmpty(t *testing.T, v any, m ...any) bool {
	t.Helper()
	if !isEmpty(v) {
		t.Errorf("expected empty%s\nactual: %#v", msg(m), v)
		return false
	}
	return true
}

func assertNotEmpty(t *testing.T, v any, m ...any) bool {
	t.Helper()
	if isEmpty(v) {
		t.Errorf("expected not empty%s", msg(m))
		return false
	}
	return true
}

func assertLen(t *testing.T, v any, n int, m ...any) bool {
	t.Helper()
	got, ok := lenOf(v)
	if !ok || got != n {
		t.Errorf("expected length %d%s\nactual: %#v", n, msg(m), v)
		return false
	}
	return true
}

func assertContains(t *testing.T, container, item any, m ...any) bool {
	t.Helper()
	if !contains(container, item) {
		t.Errorf("%#v does not contain %#v%s", container, item, msg(m))
		return false
	}
	return true
}

func assertNotContains(t *testing.T, container, item any, m ...any) bool {
	t.Helper()
	if contains(container, item) {
		t.Errorf("%#v should not contain %#v%s", container, item, msg(m))
		return false
	}
	return true
}

func assertJSONEq(t *testing.T, expected, actual string, m ...any) bool {
	t.Helper()
	var e, a any
	if err := json.Unmarshal([]byte(expected), &e); err != nil {
		t.Errorf("expected is not JSON: %v%s", err, msg(m))
		return false
	}
	if err := json.Unmarshal([]byte(actual), &a); err != nil {
		t.Errorf("actual is not JSON: %v%s", err, msg(m))
		return false
	}
	if !reflect.DeepEqual(e, a) {
		t.Errorf("JSON not equal%s\nexpected: %s\nactual:   %s", msg(m), expected, actual)
		return false
	}
	return true
}

func assertNotZero(t *testing.T, v any, m ...any) bool {
	t.Helper()
	if v == nil || reflect.ValueOf(v).IsZero() {
		t.Errorf("expected a non-zero value%s", msg(m))
		return false
	}
	return true
}

func requireNoError(t *testing.T, err error, m ...any) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v%s", err, msg(m))
	}
}

func requireTrue(t *testing.T, v bool, m ...any) {
	t.Helper()
	if !v {
		t.Fatalf("expected true%s", msg(m))
	}
}

func requireEmpty(t *testing.T, v any, m ...any) {
	t.Helper()
	if !isEmpty(v) {
		t.Fatalf("expected empty%s\nactual: %#v", msg(m), v)
	}
}

func requireNotEmpty(t *testing.T, v any, m ...any) {
	t.Helper()
	if isEmpty(v) {
		t.Fatalf("expected not empty%s", msg(m))
	}
}

func requireLen(t *testing.T, v any, n int, m ...any) {
	t.Helper()
	got, ok := lenOf(v)
	if !ok || got != n {
		t.Fatalf("expected length %d%s\nactual: %#v", n, msg(m), v)
	}
}

func requireNotNil(t *testing.T, v any, m ...any) {
	t.Helper()
	if isNil(v) {
		t.Fatalf("expected not nil%s", msg(m))
	}
}

func requireContains(t *testing.T, container, item any, m ...any) {
	t.Helper()
	if !contains(container, item) {
		t.Fatalf("%#v does not contain %#v%s", container, item, msg(m))
	}
}
