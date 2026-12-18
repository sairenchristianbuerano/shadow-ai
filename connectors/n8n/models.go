package n8n

import "strings"

// providerOf is the model provider of a "provider/model" string, as n8n's Agents
// section names it: the part before the first slash. It is empty when there is no
// slash or nothing before it.
func providerOf(model string) string {
	provider, _, ok := strings.Cut(model, "/")
	if !ok {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(provider))
}
