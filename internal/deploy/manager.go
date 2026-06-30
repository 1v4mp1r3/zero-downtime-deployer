package deploy

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type DeployOptions struct {
	HealthPath         string
	Attempts           int
	Interval           time.Duration
	PostSwitchAttempts int
	PostSwitchInterval time.Duration
}

type DeployResult struct {
	Switched   bool    `json:"switched"`
	RolledBack bool    `json:"rolled_back"`
	Active     Color   `json:"active,omitempty"`
	Previous   Color   `json:"previous,omitempty"`
	Events     []Event `json:"events"`
}

type RollbackResult struct {
	Active   Color `json:"active"`
	Previous Color `json:"previous"`
}

type Manager struct {
	Store   FileStore
	Checker HealthChecker
	Logger  EventSink
	Now     func() time.Time
}

func (m Manager) Deploy(ctx context.Context, candidate Slot, opts DeployOptions) (*DeployResult, error) {
	now := m.now()
	if candidate.Color == "" {
		return nil, errors.New("candidate slot color is required")
	}
	color, err := ParseColor(string(candidate.Color))
	if err != nil {
		return nil, err
	}
	candidate.Color = color
	if candidate.Version == "" {
		return nil, errors.New("candidate version is required")
	}
	if candidate.URL == "" {
		return nil, errors.New("candidate url is required")
	}

	result := &DeployResult{}
	state, err := m.Store.Load()
	if err != nil {
		return nil, err
	}
	state.Normalize()
	oldActive := state.Active
	oldPrevious := state.Previous

	if err := m.waitForHealthy(ctx, candidate, opts.Attempts, opts.Interval, opts.HealthPath); err != nil {
		candidate.Healthy = false
		candidate.LastCheckedAt = now
		candidate.UpdatedAt = now
		state.SetSlot(candidate)
		state.UpdatedAt = now
		_ = m.Store.Save(state)
		event := m.event(EventHealthCheckFailed, candidate, state.Active, state.Previous, fmt.Sprintf("candidate rejected: %v", err))
		result.Events = append(result.Events, event)
		_ = m.append(event)
		return result, err
	}

	candidate.Healthy = true
	candidate.LastCheckedAt = now
	candidate.UpdatedAt = now
	state.SetSlot(candidate)
	state.Active = candidate.Color
	state.Previous = oldActive
	state.UpdatedAt = now
	if err := m.Store.Save(state); err != nil {
		return nil, err
	}

	accepted := m.event(EventCandidateAccepted, candidate, candidate.Color, oldActive, "candidate passed health gate")
	switched := m.event(EventTrafficSwitched, candidate, candidate.Color, oldActive, "traffic switched to candidate")
	result.Events = append(result.Events, accepted, switched)
	_ = m.append(accepted)
	_ = m.append(switched)
	result.Switched = true
	result.Active = candidate.Color
	result.Previous = oldActive

	if opts.PostSwitchAttempts > 0 {
		interval := opts.PostSwitchInterval
		if interval <= 0 {
			interval = opts.Interval
		}
		if err := m.waitForHealthy(ctx, candidate, opts.PostSwitchAttempts, interval, opts.HealthPath); err != nil {
			rollbackState, loadErr := m.Store.Load()
			if loadErr != nil {
				return result, fmt.Errorf("post-switch health failed and state reload failed: %w", loadErr)
			}
			rollbackState.Normalize()
			updated := rollbackState.Slots[candidate.Color]
			updated.Healthy = false
			updated.LastCheckedAt = m.now()
			updated.UpdatedAt = updated.LastCheckedAt
			rollbackState.SetSlot(updated)
			if oldActive != "" {
				rollbackState.Active = oldActive
				rollbackState.Previous = oldPrevious
			}
			rollbackState.UpdatedAt = m.now()
			if saveErr := m.Store.Save(rollbackState); saveErr != nil {
				return result, fmt.Errorf("post-switch health failed and rollback save failed: %w", saveErr)
			}
			event := m.event(EventRollbackCompleted, candidate, rollbackState.Active, rollbackState.Previous, fmt.Sprintf("post-switch health failed; rolled back: %v", err))
			result.Events = append(result.Events, event)
			result.RolledBack = true
			result.Active = rollbackState.Active
			result.Previous = rollbackState.Previous
			_ = m.append(event)
			return result, fmt.Errorf("post-switch health failed; rolled back to %s: %w", rollbackState.Active, err)
		}
	}

	done := m.event(EventDeployCompleted, candidate, candidate.Color, oldActive, "deployment completed")
	result.Events = append(result.Events, done)
	_ = m.append(done)
	return result, nil
}

func (m Manager) Rollback(ctx context.Context) (*RollbackResult, error) {
	_ = ctx
	state, err := m.Store.Load()
	if err != nil {
		return nil, err
	}
	state.Normalize()
	if state.Previous == "" {
		return nil, errors.New("no previous slot available for rollback")
	}
	oldActive := state.Active
	state.Active = state.Previous
	state.Previous = oldActive
	state.UpdatedAt = m.now()
	if err := m.Store.Save(state); err != nil {
		return nil, err
	}
	slot := state.Slots[state.Active]
	event := m.event(EventManualRollback, slot, state.Active, state.Previous, "manual rollback completed")
	_ = m.append(event)
	return &RollbackResult{Active: state.Active, Previous: state.Previous}, nil
}

func (m Manager) waitForHealthy(ctx context.Context, slot Slot, attempts int, interval time.Duration, healthPath string) error {
	if attempts <= 0 {
		attempts = 1
	}
	if interval < 0 {
		interval = 0
	}
	checker := m.Checker
	if checker == nil {
		checker = HTTPHealthChecker{}
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := checker.Check(ctx, slot, healthPath); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt == attempts || interval == 0 {
			continue
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return fmt.Errorf("health gate failed after %d attempt(s): %w", attempts, lastErr)
}

func (m Manager) event(kind EventType, slot Slot, active Color, previous Color, message string) Event {
	now := m.now()
	return Event{
		ID:       fmt.Sprintf("%d-%s-%s", now.UnixNano(), kind, slot.Color),
		Time:     now,
		Type:     kind,
		Color:    slot.Color,
		Version:  slot.Version,
		Active:   active,
		Previous: previous,
		Message:  message,
	}
}

func (m Manager) append(event Event) error {
	if m.Logger == nil {
		return nil
	}
	return m.Logger.Append(event)
}

func (m Manager) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}
