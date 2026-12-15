package detecttest

import (
	"testing"

	"github.com/trustabl/shadow-ai/detect"
	"github.com/zalando/go-keyring"
)

func upBus() (bool, string) { return true, "" }

// MockKeyring returns a Keyring over an empty in-memory store. The store is
// global to go-keyring, so tests that use it must not call t.Parallel.
func MockKeyring(t testing.TB) detect.Keyring {
	t.Helper()
	keyring.MockInit()
	return detect.NewKeyring(detect.KeyringOptions{Bus: upBus})
}

// BrokenKeyring returns a Keyring whose every call fails with err. The same
// rule applies: no t.Parallel.
func BrokenKeyring(t testing.TB, err error) detect.Keyring {
	t.Helper()
	keyring.MockInitWithError(err)
	t.Cleanup(keyring.MockInit)
	return detect.NewKeyring(detect.KeyringOptions{Bus: upBus})
}
