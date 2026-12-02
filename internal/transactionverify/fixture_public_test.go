package transactionverify

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

// This is a publication boundary for generated fixture metadata, not a claim
// that a manifest alone can establish privacy, admission, or producer success.
func TestPublicFixtureManifest(t *testing.T) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(fixture(t, "fixture-manifest.json"), &doc); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"status": true, "generator": true, "nonce_bytes": true, "plugin_source": true, "serialization_bytes": true, "actual_task_or_proof_or_registration": true, "synthetic_prefix_ascii": true, "files": true}
	for key := range doc {
		if !allowed[key] {
			t.Errorf("unapproved public fixture metadata field: %s", key)
		}
	}
	if len(doc) != len(allowed) {
		t.Errorf("public fixture metadata has %d fields, want %d", len(doc), len(allowed))
	}
	for key := range allowed {
		if _, ok := doc[key]; !ok {
			t.Errorf("missing public fixture metadata field: %s", key)
		}
	}
	var manifest struct {
		Status string `json:"status"`
		Actual bool   `json:"actual_task_or_proof_or_registration"`
		Prefix string `json:"synthetic_prefix_ascii"`
		Nonce  int    `json:"nonce_bytes"`
		Bytes  int    `json:"serialization_bytes"`
		Files  map[string]struct {
			Bytes int    `json:"bytes"`
			SHA   string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(fixture(t, "fixture-manifest.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Actual || manifest.Status != "EXPECTED_FIXTURE_DATA_ONLY_NO_PRODUCER_OR_PROOF_EXECUTED" || manifest.Prefix != syntheticPrefix || manifest.Nonce != 16 || manifest.Bytes != 153 {
		t.Fatal("fixture description must remain inert expected data")
	}
	names := []string{"input.schema.json", "result.schema.json", "vectors.json", "expected-results.json", "expected-descriptor.json", "cases.json", "btc-a.envelope.json", "btc-b.envelope.json", "bch-a.envelope.json", "reject-duplicate-envelope-member.envelope.json", "reject-duplicate-input-member.envelope.json", "reject-chain-mismatch.envelope.json", "reject-expectation.envelope.json", "reject-wrong-shape.envelope.json"}
	if len(manifest.Files) != len(names) {
		t.Fatal("fixture inventory count changed")
	}
	for _, name := range names {
		item, ok := manifest.Files[name]
		if !ok {
			t.Fatalf("fixture inventory missing %s", name)
		}
		b := fixture(t, name)
		sum := sha256.Sum256(b)
		if len(b) != item.Bytes || hex.EncodeToString(sum[:]) != item.SHA {
			t.Fatalf("functional fixture bytes changed for %s", name)
		}
	}
}
