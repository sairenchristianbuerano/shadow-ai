package a2acards

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/trustabl/shadow-ai/connectors/a2acards/jcs"
)

// field is one field of an A2A 1.0 message as protobuf JSON names it.
type field struct {
	msg  string // its message type, or "" for a string or a bool
	list bool   // repeated
	dict bool   // a map of string to msg, or to strings
	// zeroless is a bool with no presence: protobuf leaves it out when false.
	zeroless bool
}

// cardSchema is A2A 1.0's Agent Card (lf.a2a.v1, as a2a-sdk 1.3.0's descriptors give
// it). A field it does not name is another version's: A2A's reference SDK serves a card
// with A2A 0.3's fields beside the 1.0 ones it signed, and its verifier reads the card
// into these types first, so a signature is checked against this form too. A field it
// names with no type, such as params, is kept whole.
var cardSchema = map[string]map[string]field{
	"AgentCard": {
		"name": {}, "description": {}, "version": {}, "documentationUrl": {}, "iconUrl": {},
		"supportedInterfaces": {msg: "AgentInterface", list: true}, "provider": {msg: "AgentProvider"},
		"capabilities": {msg: "AgentCapabilities"}, "securitySchemes": {msg: "SecurityScheme", dict: true},
		"securityRequirements": {msg: "SecurityRequirement", list: true}, "defaultInputModes": {list: true},
		"defaultOutputModes": {list: true}, "skills": {msg: "AgentSkill", list: true},
	},
	"AgentInterface": {"url": {}, "protocolBinding": {}, "tenant": {}, "protocolVersion": {}},
	"AgentProvider":  {"url": {}, "organization": {}},
	"AgentCapabilities": {
		"streaming": {}, "pushNotifications": {}, "extendedAgentCard": {},
		"extensions": {msg: "AgentExtension", list: true},
	},
	"AgentExtension": {"uri": {}, "description": {}, "required": {zeroless: true}, "params": {}},
	"SecurityScheme": {
		"apiKeySecurityScheme": {msg: "APIKeySecurityScheme"}, "httpAuthSecurityScheme": {msg: "HTTPAuthSecurityScheme"},
		"oauth2SecurityScheme": {msg: "OAuth2SecurityScheme"}, "openIdConnectSecurityScheme": {msg: "OpenIdConnectSecurityScheme"},
		"mtlsSecurityScheme": {msg: "MutualTlsSecurityScheme"},
	},
	"APIKeySecurityScheme":   {"description": {}, "location": {}, "name": {}},
	"HTTPAuthSecurityScheme": {"description": {}, "scheme": {}, "bearerFormat": {}},
	"OAuth2SecurityScheme":   {"description": {}, "flows": {msg: "OAuthFlows"}, "oauth2MetadataUrl": {}},
	"OAuthFlows": {
		"authorizationCode": {msg: "AuthorizationCodeOAuthFlow"}, "clientCredentials": {msg: "ClientCredentialsOAuthFlow"},
		"implicit": {msg: "ImplicitOAuthFlow"}, "password": {msg: "PasswordOAuthFlow"}, "deviceCode": {msg: "DeviceCodeOAuthFlow"},
	},
	"AuthorizationCodeOAuthFlow": {
		"authorizationUrl": {}, "tokenUrl": {}, "refreshUrl": {}, "scopes": {dict: true}, "pkceRequired": {zeroless: true},
	},
	"ClientCredentialsOAuthFlow":  {"tokenUrl": {}, "refreshUrl": {}, "scopes": {dict: true}},
	"ImplicitOAuthFlow":           {"authorizationUrl": {}, "refreshUrl": {}, "scopes": {dict: true}},
	"PasswordOAuthFlow":           {"tokenUrl": {}, "refreshUrl": {}, "scopes": {dict: true}},
	"DeviceCodeOAuthFlow":         {"deviceAuthorizationUrl": {}, "tokenUrl": {}, "refreshUrl": {}, "scopes": {dict: true}},
	"OpenIdConnectSecurityScheme": {"description": {}, "openIdConnectUrl": {}},
	"MutualTlsSecurityScheme":     {"description": {}},
	"SecurityRequirement":         {"schemes": {msg: "StringList", dict: true}},
	"StringList":                  {"list": {list: true}},
	"AgentSkill": {
		"id": {}, "name": {}, "description": {}, "tags": {list: true}, "examples": {list: true}, "inputModes": {list: true},
		"outputModes": {list: true}, "securityRequirements": {msg: "SecurityRequirement", list: true},
	},
}

// payloads is what a signature over the card may have signed: the card as served, and
// the card read as A2A 1.0's types when that differs.
func payloads(card []byte) [][]byte {
	var out [][]byte
	if p, err := jcs.CardPayload(card); err == nil {
		out = append(out, p)
	}
	if typed, err := as10(card); err == nil {
		if p, err := jcs.CardPayload(typed); err == nil && (len(out) == 0 || !bytes.Equal(p, out[0])) {
			out = append(out, p)
		}
	}
	return out
}

// as10 is the card with only A2A 1.0's fields, and a bool with no presence left out
// when false, as protobuf writes it.
func as10(card []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(card))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, ok := v.(map[string]any); !ok {
		return nil, errors.New("an agent card is a JSON object")
	}
	return json.Marshal(typed(v, "AgentCard"))
}

func typed(v any, msg string) any {
	obj, ok := v.(map[string]any)
	if !ok {
		return v // not this type: kept, so the check fails as it should
	}
	out := make(map[string]any, len(obj))
	for name, f := range cardSchema[msg] {
		val, present := obj[name]
		if !present {
			continue
		}
		switch {
		case f.zeroless:
			if b, ok := val.(bool); ok && !b {
				continue
			}
		case f.msg != "" && f.list:
			if list, ok := val.([]any); ok {
				items := make([]any, len(list))
				for i, item := range list {
					items[i] = typed(item, f.msg)
				}
				val = items
			}
		case f.msg != "" && f.dict:
			if m, ok := val.(map[string]any); ok {
				entries := make(map[string]any, len(m))
				for k, item := range m {
					entries[k] = typed(item, f.msg)
				}
				val = entries
			}
		case f.msg != "":
			val = typed(val, f.msg)
		}
		out[name] = val
	}
	return out
}
