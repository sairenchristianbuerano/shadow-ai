package correlate

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/state"
)

// Run turns the inputs of one run into one record per agent instance. It
// resolves devices first, then joins the inputs by their agent keys, then
// asks the state for the id of every record. After an error the state may
// already hold this run's device ids, so the caller discards it.
func Run(inputs []Input, opts Options) (Result, error) {
	if err := check(inputs, opts); err != nil {
		return Result{}, err
	}
	st := opts.State
	if st == nil {
		st = state.New()
	}
	deviceOf, devices, deviceGaps, err := resolveDevices(inputs, opts.Bundle, st, opts.At)
	if err != nil {
		return Result{}, err
	}
	keys := make([]inputKeys, len(inputs))
	for i, in := range inputs {
		var dev *device
		if deviceOf[i] >= 0 {
			dev = &devices[deviceOf[i]]
		}
		keys[i] = classify(in, dev)
	}
	join := joinAgents(inputs, keys, deviceOf, opts.Bundle)
	for _, bd := range join.buildings {
		bd.describe(inputs, keys, deviceOf, devices)
	}
	if err := identify(join.buildings, inputs, devices, st, opts.At); err != nil {
		return Result{}, err
	}
	links := buildLinks(join.buildings, keys, join.refused)
	settleOwners(join.buildings, inputs, keys, deviceOf, devices, join.refused)

	res := Result{Links: links, Unlisted: join.unlisted}
	res.NotCovered = sortedSet(append(slices.Clone(deviceGaps), join.gaps...))
	for _, bd := range join.buildings {
		res.Agents = append(res.Agents, bd.rec)
	}
	slices.SortFunc(res.Agents, func(a, b Record) int { return strings.Compare(a.ID, b.ID) })
	return res, nil
}

func check(inputs []Input, opts Options) error {
	if opts.At.IsZero() {
		return errors.New("correlate: no run time")
	}
	if opts.Bundle == nil {
		return errors.New("correlate: no signature bundle")
	}
	for i, in := range inputs {
		obs := in.Observation
		if obs.Connector == "" {
			return fmt.Errorf("correlate: input %d has no connector", i)
		}
		if err := checkClaim(in.Owner); err != nil {
			return fmt.Errorf("correlate: input %d: %w", i, err)
		}
		if obs.Kind != schema.KindAgent {
			continue
		}
		if obs.Name == "" {
			return fmt.Errorf("correlate: agent input %d has no name", i)
		}
		if !schema.ValidAgentType(obs.AgentType) {
			return fmt.Errorf("correlate: agent input %d has an unknown agent type", i)
		}
		if obs.Layer < 1 || obs.Layer > 4 {
			return fmt.Errorf("correlate: agent input %d has a layer outside 1 to 4", i)
		}
	}
	return nil
}
