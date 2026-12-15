// Package all lists every connector built into trustabl-discover. The
// command-line tool reads it. A connector is added by naming it in
// Connectors.
package all

import "github.com/trustabl/shadow-ai/connector"

// Connectors returns a fresh value of every built-in connector. No two calls
// share a connector.
func Connectors() []connector.Connector {
	return []connector.Connector{}
}

// Registry builds the registry of every built-in connector.
func Registry() (*connector.Registry, error) {
	return connector.NewRegistry(Connectors()...)
}
