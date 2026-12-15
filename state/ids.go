package state

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

// Record is one agent or device of a run, as correlation found it. Keys are
// its merge keys. FirstSeen is the earliest time a source gives (a grant date,
// a key's creation), or zero when no source gives one.
type Record struct {
	Keys      []string
	FirstSeen time.Time
}

// Identity is the stable answer for one record. Aliases are the other ids the
// record is also known by, sorted, nil when there are none. FirstSeen is UTC
// in whole seconds and never comes after the run time.
type Identity struct {
	ID        string
	Aliases   []string
	FirstSeen time.Time
}

// storedID is one id the state remembers. key is the key the id was made
// from.
type storedID struct {
	key       string
	firstSeen time.Time
}

// idTable maps ids to their entries, and each key to the id it was first
// given.
type idTable struct {
	ids  map[string]*storedID
	keys map[string]string
}

func newIDTable() idTable {
	return idTable{ids: map[string]*storedID{}, keys: map[string]string{}}
}

// kind says how one sort of record is named: its id from a key, and which of
// its keys is the primary one.
type kind struct {
	name    string
	idOf    func(string) string
	primary func([]string) (string, bool)
}

var (
	agentKind  = kind{"agent", schema.AgentID, schema.PrimaryKey}
	deviceKind = kind{"device", schema.DeviceID, devicePrimaryKey}
)

// mergeKey reports whether key is a merge key of this kind: a strong key that
// belongs to one record only. Weak and link-only keys can sit on two records,
// so they are refused.
func (k kind) mergeKey(key string) bool {
	_, ok := k.primary([]string{key})
	return ok
}

// wholeSecond returns t in UTC, cut to the second.
func wholeSecond(t time.Time) time.Time {
	return t.UTC().Truncate(time.Second)
}

// devicePrimaryKey is the key a device is known by: serial, then uuid, then
// MDM id, with a tie going to the smallest key in byte order. It is false when
// no key ranks.
func devicePrimaryKey(keys []string) (string, bool) {
	best, bestRank := "", 0
	for _, key := range keys {
		form, ok := schema.ParseKey(key)
		if !ok {
			continue
		}
		rank := 0
		switch form {
		case schema.KeyDeviceSerial:
			rank = 1
		case schema.KeyDeviceUUID:
			rank = 2
		case schema.KeyDeviceMDM:
			rank = 3
		default:
			continue
		}
		if bestRank == 0 || rank < bestRank || (rank == bestRank && key < best) {
			best, bestRank = key, rank
		}
	}
	return best, bestRank != 0
}

// IdentifyDevices gives every device of a run its id, aliases and first seen.
// It takes all the records of the run in one call, and the answers are index
// aligned with records. A device's aliases are the ids it would otherwise have
// had, so an agent on it can carry a sig key for each alias and keep its own
// id. On an error nothing changes.
func (s *State) IdentifyDevices(at time.Time, records []Record) ([]Identity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.devices.identify(deviceKind, at, records)
}

// IdentifyAgents gives every agent of a run its id, aliases and first seen. It
// takes all the records of the run in one call, and the answers are index
// aligned with records. On an error nothing changes.
//
// A stored id belongs to the record holding the key the id was made from, or
// else to the record holding the primary key among this run's keys that point
// at it. A record takes the oldest id it owns (first seen, then the smaller
// id) and lists the others, and the id its own keys would give, as aliases.
// With no id of its own it gets the id its keys give. First seen is the
// earliest of the run time, the source time and the first seen of every id the
// record owns, so it never comes after at.
func (s *State) IdentifyAgents(at time.Time, records []Record) ([]Identity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.agents.identify(agentKind, at, records)
}

func (t *idTable) identify(k kind, at time.Time, records []Record) ([]Identity, error) {
	if at.IsZero() {
		return nil, errors.New("state: no run time")
	}
	at = wholeSecond(at)

	// holder maps every key of this run to the record that holds it.
	holder := make(map[string]int)
	for i, r := range records {
		if len(r.Keys) == 0 {
			return nil, fmt.Errorf("state: %s record %d has no key", k.name, i)
		}
		for _, key := range r.Keys {
			if !k.mergeKey(key) {
				return nil, fmt.Errorf("state: %s record %d holds a key that is not one of its merge keys", k.name, i)
			}
			if j, held := holder[key]; held && j != i {
				return nil, fmt.Errorf("state: %s records %d and %d hold the same key", k.name, j, i)
			}
			holder[key] = i
		}
	}

	// pointing lists, for each stored id, the keys of this run that point at
	// it: the keys first given it, and the key it was made from.
	pointing := make(map[string][]string)
	for key := range holder {
		mapped, ok := t.keys[key]
		if ok {
			pointing[mapped] = append(pointing[mapped], key)
		}
		if made := k.idOf(key); made != mapped {
			if s := t.ids[made]; s != nil && s.key == key {
				pointing[made] = append(pointing[made], key)
			}
		}
	}

	// An id belongs to the record holding the key it was made from, else to
	// the record holding the primary key of those pointing at it.
	owned := make([][]string, len(records))
	for id, keys := range pointing {
		i, ok := holder[t.ids[id].key]
		if !ok {
			best, _ := k.primary(keys)
			i = holder[best]
		}
		owned[i] = append(owned[i], id)
	}

	out := make([]Identity, len(records))
	used := make(map[string]bool)
	for i, r := range records {
		mine := owned[i]
		slices.SortFunc(mine, func(a, b string) int {
			if c := t.ids[a].firstSeen.Compare(t.ids[b].firstSeen); c != 0 {
				return c
			}
			return strings.Compare(a, b)
		})
		primary, _ := k.primary(r.Keys)
		fresh := k.idOf(primary)
		id := fresh
		if len(mine) > 0 {
			id = mine[0]
		}
		first := at
		if !r.FirstSeen.IsZero() && wholeSecond(r.FirstSeen).Before(first) {
			first = wholeSecond(r.FirstSeen)
		}
		for _, o := range mine {
			if t.ids[o].firstSeen.Before(first) {
				first = t.ids[o].firstSeen
			}
		}
		var aliases []string
		for _, a := range append(slices.Clone(mine), fresh) {
			if a != id && !slices.Contains(aliases, a) {
				aliases = append(aliases, a)
			}
		}
		slices.Sort(aliases)
		for _, a := range append([]string{id}, aliases...) {
			if used[a] {
				return nil, fmt.Errorf("state: two %s records came to one id", k.name)
			}
			used[a] = true
		}
		out[i] = Identity{ID: id, Aliases: aliases, FirstSeen: first}
	}

	for i, r := range records {
		if s := t.ids[out[i].ID]; s != nil {
			s.firstSeen = out[i].FirstSeen
		} else {
			primary, _ := k.primary(r.Keys)
			t.ids[out[i].ID] = &storedID{key: primary, firstSeen: out[i].FirstSeen}
		}
		for _, key := range r.Keys {
			if _, ok := t.keys[key]; !ok {
				t.keys[key] = out[i].ID
			}
		}
	}
	return out, nil
}
