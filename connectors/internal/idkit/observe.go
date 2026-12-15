package idkit

import (
	"slices"
	"strings"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
)

// PrincipalConfidence is a principal observation's confidence: the provider
// named the person in a record it holds.
const PrincipalConfidence = 90

// maxKeys is the most keys the schema takes on one observation.
const maxKeys = 32

// Sink gathers the observations of one pass. An agent observation added to it
// keeps every field the connector set and gains its role and keys. From it the
// sink derives a grant observation (role access) when its evidence is an OAuth
// grant, and one principal observation (role identity) per person per pass.
type Sink struct {
	// Provider is the provider grant and principal attributes name, the same as
	// the evidence's provider.
	Provider string
	// ClientNamespace is the provider an OAuth client id belongs to, for the
	// oauth-client key: entra for an Entra app id, whichever connector read it.
	ClientNamespace string
	// Role is the agent observations' role: found, or access for a connector
	// that fills access only.
	Role connector.Role
	// Grants and People turn on the grant and principal observations.
	Grants, People bool

	obs    []schema.Observation
	people map[string]int // address to the principal's index in obs
}

// Extra is what an agent observation's fields do not say.
type Extra struct {
	// App is the agent's name for the grant's app attribute, such as Claude.
	App string
	// AdminConsent marks a grant an admin gave for the whole tenant.
	AdminConsent bool
	// PersonKeys are more keys of the person, such as entra-object:<id>.
	PersonKeys []string
	// PersonEvidence is the record that named the person, a log event or an
	// API record, for the principal to cite. When it is nil, an agent whose
	// evidence is a log event lends the principal that event, and any other
	// agent adds no principal: a principal never cites a grant.
	PersonEvidence schema.Evidence
}

// Add adds an agent observation, then its grant and its person.
func (s *Sink) Add(agent schema.Observation, x Extra) {
	agent.Role = string(s.Role)
	client, _ := agent.Evidence["client_id"].(string)
	if client == "" {
		client = clientOf(agent.Fingerprint)
	}
	agent.Keys = keySet(nil, agent.Fingerprint, clientKey(s.ClientNamespace, client), appKey(agent.Fingerprint))
	s.obs = append(s.obs, agent)
	if s.Grants && agent.Evidence["kind"] == "oauth_grant" && client != "" {
		s.obs = append(s.obs, s.grant(agent, client, x))
	}
	if s.People && agent.Person != "" {
		s.person(agent, x)
	}
}

// Observations returns what was added, in the order it was added.
func (s *Sink) Observations() []schema.Observation {
	return slices.Clone(s.obs)
}

func (s *Sink) grant(a schema.Observation, client string, x Extra) schema.Observation {
	attrs := schema.Attributes{"provider": s.Provider, "client_id": client}
	if scopes, ok := a.Evidence["scopes"].([]string); ok && len(scopes) > 0 {
		attrs["scopes"] = slices.Clone(scopes)
	}
	if a.Person != "" {
		attrs["person"] = a.Person
	}
	if at, ok := a.Evidence["granted_at"].(string); ok && at != "" {
		attrs["granted_at"] = at
	}
	if x.AdminConsent {
		attrs["admin_consent"] = true
	}
	if x.App != "" {
		attrs["app"] = x.App
	}
	return schema.Observation{
		Kind:       schema.KindGrant,
		Role:       string(connector.RoleAccess),
		Source:     a.Source,
		ObservedAt: a.ObservedAt,
		Confidence: a.Confidence,
		Evidence:   cloneEvidence(a.Evidence),
		Keys:       slices.Clone(a.Keys),
		Attributes: attrs,
	}
}

// person adds the person a sighting names, once per pass. A later sighting
// adds its keys and, when it is the latest yet, gives the principal its time
// and evidence.
func (s *Sink) person(a schema.Observation, x Extra) {
	ev := personEvidence(a.Evidence, x.PersonEvidence)
	if ev == nil {
		return
	}
	if i, seen := s.people[a.Person]; seen {
		p := &s.obs[i]
		p.Keys = keySet(p.Keys, x.PersonKeys...)
		if a.ObservedAt > p.ObservedAt {
			p.ObservedAt, p.Evidence = a.ObservedAt, ev
		}
		return
	}
	if s.people == nil {
		s.people = map[string]int{}
	}
	s.people[a.Person] = len(s.obs)
	s.obs = append(s.obs, schema.Observation{
		Kind:       schema.KindPrincipal,
		Role:       string(connector.RoleIdentity),
		Source:     a.Source,
		ObservedAt: a.ObservedAt,
		Confidence: PrincipalConfidence,
		Evidence:   ev,
		Keys:       keySet(nil, append([]string{"email:" + a.Person}, x.PersonKeys...)...),
		Attributes: schema.Attributes{"address": a.Person, "principal_type": "person", "provider": s.Provider},
	})
}

// personEvidence is what a principal cites: the record the connector gave, or
// the agent's own log event without its other fields. Nil when neither is
// there.
func personEvidence(agent, given schema.Evidence) schema.Evidence {
	if given != nil {
		return cloneEvidence(given)
	}
	if agent["kind"] != "log_event" {
		return nil
	}
	ev := schema.Evidence{}
	for _, k := range []string{"kind", "provider", "event", "event_id", "at"} {
		if v, ok := agent[k]; ok {
			ev[k] = v
		}
	}
	return ev
}

// clientOf is the client id a fingerprint names: oauth:<client>:<address> or
// platform:<platform>:<id>.
func clientOf(fp string) string {
	if rest, ok := strings.CutPrefix(fp, "oauth:"); ok {
		if i := strings.LastIndex(rest, ":"); i > 0 {
			return rest[:i]
		}
		return ""
	}
	if rest, ok := strings.CutPrefix(fp, "platform:"); ok {
		if _, id, ok := strings.Cut(rest, ":"); ok {
			return id
		}
	}
	return ""
}

func clientKey(namespace, client string) string {
	if namespace == "" || client == "" {
		return ""
	}
	return "oauth-client:" + namespace + ":" + client
}

// appKey is the entra-app key of an Entra app-level record, or "".
func appKey(fp string) string {
	if id, ok := strings.CutPrefix(fp, "platform:entra:"); ok {
		return "entra-app:" + strings.ToLower(id)
	}
	return ""
}

// keySet adds to keys each key the schema takes, and returns a sorted set of at
// most maxKeys. An empty or refused key is left out.
func keySet(keys []string, more ...string) []string {
	out := slices.Clone(keys)
	for _, k := range more {
		if k == "" || slices.Contains(out, k) {
			continue
		}
		if _, ok := schema.ParseKey(k); ok {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	if len(out) > maxKeys {
		out = out[:maxKeys]
	}
	return out
}

func cloneEvidence(e schema.Evidence) schema.Evidence {
	c := make(schema.Evidence, len(e))
	for k, v := range e {
		if list, ok := v.([]string); ok {
			v = slices.Clone(list)
		}
		c[k] = v
	}
	return c
}
