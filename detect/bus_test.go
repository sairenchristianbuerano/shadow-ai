package detect

import "testing"

func TestSessionBus(t *testing.T) {
	cases := []struct {
		name  string
		env   string
		files []string
		up    bool
	}{
		{"address", "unix:path=/run/user/1000/bus", nil, true},
		{"autolaunch", "autolaunch:", nil, false},
		{"autolaunch scope", "autolaunch:scope=x", nil, false},
		{"bus file", "", []string{"/run/user/1000/bus"}, true},
		{"session file", "", []string{"/run/user/1000/dbus-session"}, true},
		{"other user file", "", []string{"/run/user/1001/bus"}, false},
		{"nothing", "", nil, false},
	}
	for _, c := range cases {
		getenv := func(k string) (string, bool) {
			if k == "DBUS_SESSION_BUS_ADDRESS" && c.env != "" {
				return c.env, true
			}
			return "", false
		}
		exists := func(p string) bool {
			for _, f := range c.files {
				if f == p {
					return true
				}
			}
			return false
		}
		up, why := sessionBus(getenv, exists, 1000)
		if up != c.up {
			t.Errorf("%s: up = %v", c.name, up)
		}
		if !up && why != "no D-Bus session, so no Secret Service" {
			t.Errorf("%s: reason %q", c.name, why)
		}
	}
}
