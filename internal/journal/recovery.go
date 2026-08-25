package journal

import (
	"encoding/json"
	"errors"
	"sort"
)

type RecoveryPlan struct {
	Revision uint64             `json:"revision"`
	Runs     map[string][]Event `json:"runs"`
	Global   []Event            `json:"global"`
}

func (s *Store) BuildRecoveryPlan(after uint64) (RecoveryPlan, error) {
	plan := RecoveryPlan{
		Runs: make(map[string][]Event),
	}
	summary, err := s.Replay(ReplayFilter{AfterRevision: after}, func(event Event) error {
		if event.RunID == "" {
			plan.Global = append(plan.Global, event)
		} else {
			plan.Runs[event.RunID] = append(plan.Runs[event.RunID], event)
		}
		return nil
	})
	if err != nil {
		return RecoveryPlan{}, err
	}
	plan.Revision = summary.LastRevision
	return plan, nil
}

func (p RecoveryPlan) Validate() error {
	last := uint64(0)
	all := make([]Event, 0, len(p.Global))
	all = append(all, p.Global...)
	for runID, events := range p.Runs {
		if runID == "" {
			return errors.New("recovery plan has empty run identity")
		}
		for _, event := range events {
			if event.RunID != runID {
				return errors.New("recovery event is assigned to wrong run")
			}
		}
		all = append(all, events...)
	}
	sort.Slice(all, func(left, right int) bool {
		return all[left].Revision < all[right].Revision
	})
	for _, event := range all {
		if event.Revision <= last || event.ID == "" || event.Kind == "" || !json.Valid(event.Payload) {
			return errors.New("recovery plan event is invalid")
		}
		last = event.Revision
	}
	if len(all) > 0 && p.Revision != last {
		return errors.New("recovery plan revision does not match events")
	}
	return nil
}

func (p RecoveryPlan) RunIDs() []string {
	ids := make([]string, 0, len(p.Runs))
	for runID := range p.Runs {
		ids = append(ids, runID)
	}
	sort.Strings(ids)
	return ids
}
