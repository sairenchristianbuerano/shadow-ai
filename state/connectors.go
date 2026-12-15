package state

import (
	"errors"
	"regexp"
	"time"
)

// connector is what the state remembers about one source of data.
type connector struct {
	announced bool
	skipped   bool
	lastOK    time.Time
}

var connectorShape = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

var errConnectorID = errors.New("state: not a valid connector id")

// entry returns the connector, made when it is new. The caller holds mu.
func (s *State) entry(id string) (*connector, error) {
	if !connectorShape.MatchString(id) {
		return nil, errConnectorID
	}
	c := s.connectors[id]
	if c == nil {
		c = &connector{}
		s.connectors[id] = c
	}
	return c, nil
}

// Announced reports whether the connector's tools were announced in an earlier
// run.
func (s *State) Announced(connector string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.connectors[connector]
	return c != nil && c.announced
}

// MarkAnnounced records that the connector's tools were announced.
func (s *State) MarkAnnounced(connector string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.entry(connector)
	if err != nil {
		return err
	}
	c.announced = true
	return nil
}

// Skipped reports whether the user skipped the connector's prompt.
func (s *State) Skipped(connector string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.connectors[connector]
	return c != nil && c.skipped
}

// MarkSkipped records that the user skipped the connector's prompt.
func (s *State) MarkSkipped(connector string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.entry(connector)
	if err != nil {
		return err
	}
	c.skipped = true
	return nil
}

// LastOK is when the connector last read in full, in UTC. It is false
// when there has been none.
func (s *State) LastOK(connector string) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.connectors[connector]
	if c == nil || c.lastOK.IsZero() {
		return time.Time{}, false
	}
	return c.lastOK, true
}

// SetLastOK records when the connector last read in full, cut to whole
// seconds in UTC. A connector that failed keeps the time it had.
func (s *State) SetLastOK(connector string, at time.Time) error {
	if at.IsZero() {
		return errors.New("state: no time given for the last good run")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.entry(connector)
	if err != nil {
		return err
	}
	c.lastOK = wholeSecond(at)
	return nil
}
