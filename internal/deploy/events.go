package deploy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type EventType string

const (
	EventHealthCheckFailed EventType = "health_check_failed"
	EventCandidateAccepted EventType = "candidate_accepted"
	EventTrafficSwitched   EventType = "traffic_switched"
	EventRollbackCompleted EventType = "rollback_completed"
	EventDeployCompleted   EventType = "deploy_completed"
	EventManualRollback    EventType = "manual_rollback"
)

type Event struct {
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	Type     EventType `json:"type"`
	Color    Color     `json:"color,omitempty"`
	Version  string    `json:"version,omitempty"`
	Active   Color     `json:"active,omitempty"`
	Previous Color     `json:"previous,omitempty"`
	Message  string    `json:"message"`
}

type EventSink interface {
	Append(event Event) error
}

type JSONLEventLogger struct {
	Path string
}

func (l JSONLEventLogger) Append(event Event) error {
	if l.Path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o755); err != nil {
		return fmt.Errorf("create event directory: %w", err)
	}
	file, err := os.OpenFile(l.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open event log: %w", err)
	}
	defer file.Close()
	if err := json.NewEncoder(file).Encode(event); err != nil {
		return fmt.Errorf("write event: %w", err)
	}
	return nil
}
