package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Color string

const (
	ColorBlue  Color = "blue"
	ColorGreen Color = "green"
)

var ErrNoActiveSlot = errors.New("no active slot configured")

func ParseColor(raw string) (Color, error) {
	switch Color(strings.ToLower(strings.TrimSpace(raw))) {
	case ColorBlue:
		return ColorBlue, nil
	case ColorGreen:
		return ColorGreen, nil
	default:
		return "", fmt.Errorf("unsupported slot color %q", raw)
	}
}

func (c Color) Other() Color {
	if c == ColorBlue {
		return ColorGreen
	}
	return ColorBlue
}

type Slot struct {
	Color         Color     `json:"color"`
	Version       string    `json:"version"`
	URL           string    `json:"url"`
	Healthy       bool      `json:"healthy"`
	LastCheckedAt time.Time `json:"last_checked_at,omitempty"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type State struct {
	Active    Color          `json:"active,omitempty"`
	Previous  Color          `json:"previous,omitempty"`
	Slots     map[Color]Slot `json:"slots"`
	UpdatedAt time.Time      `json:"updated_at"`
}

func NewState(active Slot, now time.Time) *State {
	active.Color, _ = ParseColor(string(active.Color))
	active.UpdatedAt = now
	if active.LastCheckedAt.IsZero() {
		active.LastCheckedAt = now
	}
	return &State{
		Active:    active.Color,
		Slots:     map[Color]Slot{active.Color: active},
		UpdatedAt: now,
	}
}

func EmptyState() *State {
	return &State{Slots: map[Color]Slot{}}
}

func (s *State) Normalize() {
	if s.Slots == nil {
		s.Slots = map[Color]Slot{}
	}
	for color, slot := range s.Slots {
		if slot.Color == "" {
			slot.Color = color
			s.Slots[color] = slot
		}
	}
}

func (s *State) ActiveSlot() (Slot, error) {
	s.Normalize()
	if s.Active == "" {
		return Slot{}, ErrNoActiveSlot
	}
	slot, ok := s.Slots[s.Active]
	if !ok {
		return Slot{}, fmt.Errorf("active slot %q is missing from state", s.Active)
	}
	return slot, nil
}

func (s *State) SetSlot(slot Slot) {
	s.Normalize()
	s.Slots[slot.Color] = slot
}

type FileStore struct {
	Path string
}

func (s FileStore) Load() (*State, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return EmptyState(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	state.Normalize()
	return &state, nil
}

func (s FileStore) Save(state *State) error {
	state.Normalize()
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write temporary state: %w", err)
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}
