//go:build ignore

package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineConsumer(t *testing.T) {
	raw := actualFixture(t)
	failed := bytes.Replace(raw, []byte("\"verified_synthetic\""), []byte("\"not_success\""), 1)
	if bytes.Equal(raw, failed) {
		t.Fatal("negative fixture was not changed")
	}
	for _, tc := range []struct {
		name    string
		body    []byte
		status  int
		wantErr bool
	}{
		{"success", raw, http.StatusOK, false},
		{"synthetic_non_success", failed, http.StatusOK, true},
		{"synthetic_http_404", raw, http.StatusNotFound, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Deliberately bypass the CLI digest gate to test downstream rejection.
			pc, err := consume(context.Background(), string(tc.body), tc.status)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%t; want error=%t", err != nil, tc.wantErr)
			}
			if pc == nil {
				t.Fatal("pipeline context was not returned")
			}
			out, delivered := pc.StepOutputs["handoff"]
			if delivered == tc.wantErr {
				t.Fatal("downstream handoff did not match the result")
			}
			if tc.wantErr {
				return
			}
			body, ok := pc.StepOutputs["read"]["body"].(map[string]any)
			if !ok || body["input_count"] != float64(1) {
				t.Fatal("the released HTTP step did not expose parsed JSON")
			}
			if out["status"] != body["status"] || out["mode"] != body["mode"] ||
				out["total_output_sats"] != body["total_output_sats"] ||
				out["total_output_sats"] != "0" {
				t.Fatal("downstream values did not match parsed producer output")
			}
		})
	}
}

func TestOfflineConsumerRejectsChangedCLIInput(t *testing.T) {
	raw := actualFixture(t)
	changed := bytes.Replace(raw, []byte("\"verified_synthetic\""), []byte("\"rejected_synthetic\""), 1)
	if len(changed) != len(raw) || bytes.Equal(changed, raw) {
		t.Fatal("expected a same-size, changed fixture")
	}
	owned := t.TempDir()
	if err := os.WriteFile(filepath.Join(owned, artifactName), changed, 0o600); err != nil {
		t.Fatal("could not write owned fixture")
	}
	pc, err := consumeFixture(context.Background(), owned)
	if err == nil || pc != nil {
		t.Fatal("CLI digest gate did not reject before pipeline creation")
	}
}

func TestOfflineConsumerUsesCheckedSnapshot(t *testing.T) {
	owned := t.TempDir()
	path := filepath.Join(owned, artifactName)
	if err := os.WriteFile(path, actualFixture(t), 0o600); err != nil {
		t.Fatal("could not write owned fixture")
	}
	checked, err := loadFixture(owned)
	if err != nil {
		t.Fatal("owned fixture failed identity checks")
	}
	snapshot := string(checked)
	checked[0] ^= 1
	if err := os.WriteFile(path, checked, 0o600); err != nil {
		t.Fatal("could not replace owned fixture")
	}
	pc, err := consume(context.Background(), snapshot, http.StatusOK)
	if err != nil || pc == nil || pc.StepOutputs["handoff"]["status"] != "verified_synthetic" {
		t.Fatal("checked payload was not preserved independently of mutable sources")
	}
}

func actualFixture(t *testing.T) []byte {
	t.Helper()
	dir := os.Getenv("SYNTHETIC_ARTIFACT_DIR")
	if dir == "" {
		t.Fatal("SYNTHETIC_ARTIFACT_DIR must name the fresh producer output")
	}
	raw, err := loadFixture(dir)
	if err != nil {
		t.Fatal("the actual producer fixture did not pass identity checks")
	}
	return raw
}
