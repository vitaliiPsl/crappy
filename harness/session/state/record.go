package state

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
)

type Record struct {
	ID        string                     `json:"id"`
	CreatedAt time.Time                  `json:"created_at"`
	UpdatedAt time.Time                  `json:"updated_at"`
	Values    map[string]json.RawMessage `json:"values,omitempty"`
}

func NewRecord(values map[string]any) (Record, error) {
	now := time.Now().UTC()
	record := Record{
		ID:        uuid.NewString(),
		CreatedAt: now,
		UpdatedAt: now,
	}

	if len(values) == 0 {
		return record, nil
	}

	record.Values = make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		encoded, err := encodeValue(key, value)
		if err != nil {
			return Record{}, err
		}

		record.Values[key] = encoded
	}

	return record, nil
}

func (r Record) clone() Record {
	r.Values = maps.Clone(r.Values)
	for key, value := range r.Values {
		r.Values[key] = bytes.Clone(value)
	}

	return r
}

func SortByRecency(records []Record) {
	slices.SortFunc(records, func(a, b Record) int {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.ID, b.ID))
	})
}

func encodeValue(key string, value any) (json.RawMessage, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode session value %q: %w", key, err)
	}

	return encoded, nil
}
