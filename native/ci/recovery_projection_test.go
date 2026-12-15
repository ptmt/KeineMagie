package main

import (
	"encoding/json"
	"os"
	"testing"
)

// Run through a go test overlay; no production credentials or network.
func TestExportRecoveryProjection(t *testing.T) {
	service, _, owner, _ := batchScenario(t, true, true)
	jobs, err := service.store.list(owner)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(jobs[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("KM_RECOVERY_JSON"), data, 0600); err != nil {
		t.Fatal(err)
	}
}
