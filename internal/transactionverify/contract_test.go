package transactionverify

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func failureIs(t *testing.T, err error, category, reason string) {
	t.Helper()
	var got *failure
	if !errors.As(err, &got) || got.category != category || (reason != "" && got.reason != reason) {
		t.Fatalf("want %s/%s, got %v", category, reason, err)
	}
}

func TestContractSchemaBytes(t *testing.T) {
	for name, want := range map[string]string{
		"transaction-verifier-synthetic-v2.input.schema.json":  "156e8602c917318df3a2152b6df9cd04515027af09f5245b6ccb79394d5dc6b4",
		"transaction-verifier-synthetic-v2.result.schema.json": "ff865d09d1ac3715b0f6c38aba1ab9c723e52aecbb167740abe47560ad3bd368",
	} {
		b, err := os.ReadFile(filepath.Join("..", "..", "schemas", name))
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != want {
			t.Fatal("schema byte drift")
		}
	}
}

func TestDecodePositives(t *testing.T) {
	for _, name := range []string{"btc-a", "btc-b", "bch-a"} {
		e, in, err := decodeEnvelope(bytes.NewReader(fixture(t, name+".envelope.json")))
		if err != nil {
			t.Fatalf("%s: expected accepted synthetic envelope: %v", name, err)
		}
		if e.TaskID != "fixture-task-"+name || e.LeaseID != "fixture-lease-"+name || in.Chain != name[:3] {
			t.Fatal("identity binding")
		}
	}
}

func TestDecodeStrictNegatives(t *testing.T) {
	base := string(fixture(t, "btc-a.envelope.json"))
	cases := []struct{ name, data, category string }{
		{"duplicate_root", string(fixture(t, "reject-duplicate-envelope-member.envelope.json")), "invalid_envelope"},
		{"escaped_duplicate_input", string(fixture(t, "reject-duplicate-input-member.envelope.json")), "invalid_input"},
		{"chain_binding", string(fixture(t, "reject-chain-mismatch.envelope.json")), "profile_mismatch"},
		{"input_shape", string(fixture(t, "reject-wrong-shape.envelope.json")), "invalid_input"},
		{"shape_before_identity", replaceInput(t, strings.Replace(base, "compute.v1alpha1", "other", 1), `[]`), "invalid_input"},
		{"type_before_identity", strings.Replace(strings.Replace(base, "compute.v1alpha1", "other", 1), `"expected_output_total_sats":"0"`, `"expected_output_total_sats":0`, 1), "invalid_input"},
		{"unknown_root", strings.Replace(base, `"task_id":`, `"unrecognized":0,"task_id":`, 1), "invalid_envelope"},
		{"case_sensitive_root", strings.Replace(base, `"task_id":`, `"TASK_ID":`, 1), "invalid_envelope"},
		{"duplicate_input_identical", strings.Replace(base, `"chain":"btc"`, `"chain":"btc","chain":"btc"`, 1), "invalid_input"},
		{"duplicate_input_conflict", strings.Replace(base, `"chain":"btc"`, `"chain":"bch","chain":"btc"`, 1), "invalid_input"},
		{"duplicate_config", strings.Replace(base, `"plugin_id":"workflow-plugin-crypto"`, `"plugin_id":"workflow-plugin-crypto","plugin_id":"workflow-plugin-crypto"`, 1), "invalid_envelope"},
		{"unknown_input", strings.Replace(base, `"chain":"btc"`, `"CHAIN":"btc"`, 1), "invalid_input"},
		{"multiple_documents", base + `{}`, "invalid_envelope"},
		{"too_large", strings.Repeat(" ", maxEnvelope) + base, "invalid_envelope"},
		{"null_input", replaceInput(t, base, `null`), "invalid_input"},
		{"wrong_type", strings.Replace(base, `"expected_output_total_sats":"0"`, `"expected_output_total_sats":0`, 1), "invalid_input"},
		{"raw_invalid", strings.Replace(base, `"raw_transaction_hex":"`, `"raw_transaction_hex":"z`, 1), "invalid_input"},
		{"missing_task", strings.Replace(base, `"task_id":"fixture-task-btc-a"`, `"task_id":""`, 1), "invalid_envelope"},
		{"wrong_protocol", strings.Replace(base, `compute.v1alpha1`, `other`, 1), "invalid_envelope"},
		{"wrong_operation", strings.Replace(base, `verify_transaction`, `other`, 1), "invalid_envelope"},
		{"wrong_config_ref", strings.Replace(base, `config://`, `https://`, 1), "invalid_envelope"},
		{"nonempty_environment", strings.Replace(base, `"input":`, `"env":{"ANY":"value"},"input":`, 1), "invalid_envelope"},
		{"negative_limits", strings.Replace(base, `"input":`, `"limits":{"runtime_seconds":-1},"input":`, 1), "invalid_envelope"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := decodeEnvelope(strings.NewReader(c.data))
			failureIs(t, err, c.category, "")
		})
	}
}

func replaceInput(t *testing.T, base, replacement string) string {
	t.Helper()
	var e map[string]json.RawMessage
	if err := json.Unmarshal([]byte(base), &e); err != nil {
		t.Fatal(err)
	}
	e["input"] = json.RawMessage(replacement)
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
