package capability

import (
	"encoding/json"
	"errors"
	"time"
)

type Capability struct {
	ID               string
	Name             string
	Description      string
	Category         string
	Builtin          bool
	Enabled          bool
	Version          int
	ExecutorType     string // template, external, etc.
	Handler          string // echo, alert, curl, bash
	ContractSchema   json.RawMessage
	ParamsSchema     json.RawMessage
	Defaults         json.RawMessage
	ConfigSchema     json.RawMessage
	AllowedOverrides json.RawMessage
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

var (
	ErrInvalidName = errors.New("capability: invalid name")
	ErrNotFound    = errors.New("capability: not found")
	ErrConflict    = errors.New("capability: conflict")
)

func ValidName(name string) bool {
	if len(name) == 0 || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func (c Capability) Validate() error {
	if !ValidName(c.Name) {
		return ErrInvalidName
	}
	if c.Version < 1 {
		return ErrInvalidName
	}
	if c.ExecutorType == "" {
		c.ExecutorType = "template"
	}
	return nil
}

type WorkerCapabilityConfig struct {
	WorkerID        string
	CapabilityName  string
	ContractVersion int
	Enabled         bool
	Params          json.RawMessage
	Overrides       json.RawMessage
	SyncedAt        time.Time
	UpdatedAt       time.Time
}

// SyncResult is returned to workers on register/sync: contract + defaults + config.
type SyncResult struct {
	Name             string          `json:"name"`
	Version          int             `json:"version"`
	Description      string          `json:"description,omitempty"`
	Category         string          `json:"category,omitempty"`
	ExecutorType     string          `json:"executor_type,omitempty"`
	Handler          string          `json:"handler,omitempty"`
	Enabled          bool            `json:"enabled"`
	ContractSchema   json.RawMessage `json:"contract_schema,omitempty"`
	ParamsSchema     json.RawMessage `json:"params_schema,omitempty"`
	Defaults         json.RawMessage `json:"defaults,omitempty"`
	ConfigSchema     json.RawMessage `json:"config_schema,omitempty"`
	AllowedOverrides json.RawMessage `json:"allowed_overrides,omitempty"`
	Params           json.RawMessage `json:"params,omitempty"`
	Overrides        json.RawMessage `json:"overrides,omitempty"`
}
