package fleetqa

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type blockedModel struct{ t *testing.T }

func (m blockedModel) CompleteJSON(context.Context, string, string, int, json.RawMessage) (string, error) {
	m.t.Fatal("provider called after opt-out")
	return "", nil
}

// A nil Store here ensures disabled requests cannot even read source data.
func TestDisabledAIStopsBeforeReadingSources(t *testing.T) {
	service := Service{Model: blockedModel{t}, AIEnabled: func(context.Context, string) (bool, error) { return false, nil }}
	result, err := service.Ask(context.Background(), "tenant", "Question")
	if err != nil || result.Status != "disabled" || len(result.Sources) != 0 {
		t.Fatalf("unexpected disabled result: %+v %v", result, err)
	}
	service.AIEnabled = func(context.Context, string) (bool, error) { return false, errors.New("policy unavailable") }
	if result, err = service.Ask(context.Background(), "tenant", "Question"); err == nil || result.Status != "unavailable" {
		t.Fatalf("expected fail-closed result: %+v %v", result, err)
	}
}
