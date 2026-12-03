package main

import (
	"errors"
	"github.com/google/uuid"
)

func prototypeBatch(raw string, projected bool) (uuid.UUID, error) {
	if raw == "" {
		return uuid.Nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil || id.String() != raw || !projected {
		return uuid.Nil, errors.New("invalid operator-selected prototype batch")
	}
	return id, nil
}
