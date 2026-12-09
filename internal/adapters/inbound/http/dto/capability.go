package dto

import (
	"encoding/json"
	"time"
)

type CapabilityRequest struct {
	Name             string          `json:"name"`
	Description      string          `json:"description,omitempty"`
	Category         string          `json:"category,omitempty"`
	ExecutorType     string          `json:"executor_type,omitempty"`
	Handler          string          `json:"handler,omitempty"`
	Enabled          *bool           `json:"enabled,omitempty"`
	ContractSchema   json.RawMessage `json:"contract_schema,omitempty"`
	ParamsSchema     json.RawMessage `json:"params_schema,omitempty"`
	Defaults         json.RawMessage `json:"defaults,omitempty"`
	ConfigSchema     json.RawMessage `json:"config_schema,omitempty"`
	AllowedOverrides json.RawMessage `json:"allowed_overrides,omitempty"`
}

type CapabilityResponse struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Description      string          `json:"description,omitempty"`
	Category         string          `json:"category,omitempty"`
	Builtin          bool            `json:"builtin"`
	Enabled          bool            `json:"enabled"`
	Version          int             `json:"version"`
	ExecutorType     string          `json:"executor_type,omitempty"`
	Handler          string          `json:"handler,omitempty"`
	ContractSchema   json.RawMessage `json:"contract_schema,omitempty"`
	ParamsSchema     json.RawMessage `json:"params_schema,omitempty"`
	Defaults         json.RawMessage `json:"defaults,omitempty"`
	ConfigSchema     json.RawMessage `json:"config_schema,omitempty"`
	AllowedOverrides json.RawMessage `json:"allowed_overrides,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type CapabilitiesListResponse struct {
	Capabilities []CapabilityResponse `json:"capabilities"`
}

type CapabilitySyncRequest struct {
	WorkerID     string   `json:"worker_id,omitempty"`
	Capabilities []string `json:"capabilities"`
}

type CapabilitySyncItem struct {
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

type CapabilitySyncResponse struct {
	Capabilities []CapabilitySyncItem `json:"capabilities"`
}
