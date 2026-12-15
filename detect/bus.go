package detect

import (
	"path"
	"strconv"
	"strings"
)

const noBusReason = "no D-Bus session, so no Secret Service"

// sessionBus reports whether a D-Bus session bus can be reached without
// starting one. It follows the lookup of the D-Bus library the keychain
// uses, which would otherwise run dbus-launch from PATH and leave a daemon
// behind. The paths are Linux paths on purpose.
func sessionBus(getenv func(string) (string, bool), exists func(string) bool, uid int) (bool, string) {
	if v, ok := getenv("DBUS_SESSION_BUS_ADDRESS"); ok && v != "" && !strings.HasPrefix(v, "autolaunch:") {
		return true, ""
	}
	dir := path.Join("/run/user", strconv.Itoa(uid))
	if exists(path.Join(dir, "bus")) || exists(path.Join(dir, "dbus-session")) {
		return true, ""
	}
	return false, noBusReason
}
