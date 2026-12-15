// Package detect finds which sources are present on this machine and which
// credentials are available for them, reading local signals only. It looks
// for a credential in variables, then the keychain, then what a connector
// found itself. It also asks the person at a terminal for what is missing.
package detect
