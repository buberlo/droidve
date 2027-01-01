package protocol

import (
	"bytes"
	"encoding/json"
	"io"
)

// WorkerIdentity is the on-disk worker pairing record.
type WorkerIdentity struct {
	NodeID        string `json:"node_id"`
	NodeName      string `json:"node_name"`
	NodeToken     string `json:"node_token"`
	ControllerURL string `json:"controller_url"`
	CAFingerprint string `json:"ca_fingerprint,omitempty"`
}

// CompatibleSettings requires a single supported settings object.
// A newer release may add constraints to nested access grants or guest
// settings. Never publish an older interpretation that silently drops them.
func CompatibleSettings(data []byte, target any) bool {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(target) == nil && dec.Decode(new(any)) == io.EOF
}
