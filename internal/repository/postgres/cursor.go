package postgres

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type cursorPayload struct {
	CA time.Time `json:"ca"`
	ID string    `json:"id"`
}

func encodeCursor(ca time.Time, id uuid.UUID) (string, error) {
	b, err := json.Marshal(cursorPayload{CA: ca, ID: id.String()})
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

func decodeCursor(s string) (*cursorPayload, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	var p cursorPayload
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	return &p, nil
}
