package transactionverify

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
)

func members(t reflect.Type) map[string]bool {
	out := make(map[string]bool)
	for i := 0; i < t.NumField(); i++ {
		out[strings.Split(t.Field(i).Tag.Get("json"), ",")[0]] = true
	}
	return out
}

var memberSets = map[string]map[string]bool{
	"":                members(reflect.TypeFor[envelope]()),
	"input":           members(reflect.TypeFor[input]()),
	"provider_config": members(reflect.TypeFor[protocol.ProviderConfig]()),
	"limits":          members(reflect.TypeFor[protocol.ResourceLimits]()),
}

func jsonCategory(path []string) string {
	if len(path) > 0 && path[0] == "input" {
		return "invalid_input"
	}
	return "invalid_envelope"
}

// scanJSON rejects duplicate decoded keys before Go's last-key-wins decoder.
// Private key paths select only a fixed diagnostic category; no path is emitted.
func scanJSON(d *json.Decoder, path []string) error {
	category := jsonCategory(path)
	if len(path) > 16 {
		return reject(category, "depth")
	}
	token, err := d.Token()
	if err != nil {
		return reject(category, "json")
	}
	if len(path) == 1 && path[0] == "input" && token != json.Delim('{') {
		return reject("invalid_input", "type")
	}
	if len(path) == 2 && path[0] == "input" {
		if _, ok := token.(string); !ok {
			return reject("invalid_input", "type")
		}
	}
	delim, compound := token.(json.Delim)
	if !compound {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		var allowed map[string]bool
		if len(path) == 0 {
			allowed = memberSets[""]
		} else if len(path) == 1 {
			allowed = memberSets[path[0]]
		}
		for d.More() {
			token, err = d.Token()
			if err != nil {
				return reject(category, "json")
			}
			key, ok := token.(string)
			if !ok {
				return reject(category, "json")
			}
			if seen[key] {
				return reject(category, "duplicate_member")
			}
			seen[key] = true
			if allowed != nil && !allowed[key] {
				return reject(category, "unknown_member")
			}
			if err := scanJSON(d, append(path, key)); err != nil {
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim('}') {
			return reject(category, "json")
		}
		if len(path) == 1 && path[0] == "input" && len(seen) != len(memberSets["input"]) {
			return reject("invalid_input", "required_members")
		}
	case '[':
		for d.More() {
			if err := scanJSON(d, append(path, "[]")); err != nil {
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim(']') {
			return reject(category, "json")
		}
	default:
		return reject(category, "json")
	}
	return nil
}

func lowerHex(s string, length int) bool {
	if len(s) != length {
		return false
	}
	for _, c := range []byte(s) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func decodeEnvelope(r io.Reader) (envelope, input, error) {
	var e envelope
	var in input
	bad := func(category, reason string) (envelope, input, error) { return e, in, reject(category, reason) }
	if r == nil {
		return bad("invalid_envelope", "reader")
	}
	b, err := io.ReadAll(io.LimitReader(r, maxEnvelope+1))
	if err != nil || len(b) > maxEnvelope || !utf8.Valid(b) {
		return bad("invalid_envelope", "bounds_or_encoding")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := scanJSON(d, nil); err != nil {
		return e, in, err
	}
	if _, err := d.Token(); err != io.EOF {
		return bad("invalid_envelope", "multiple_documents")
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return bad("invalid_envelope", "type")
	}
	if e.ProtocolVersion != protocol.Version || e.WorkloadKind != protocol.WorkloadProvider || e.Operation != "verify_transaction" ||
		len(e.TaskID) == 0 || len(e.TaskID) > 128 || strings.TrimSpace(e.TaskID) != e.TaskID ||
		len(e.LeaseID) == 0 || len(e.LeaseID) > 128 || strings.TrimSpace(e.LeaseID) != e.LeaseID || len(e.Env) != 0 {
		return bad("invalid_envelope", "identity")
	}
	if err := e.Limits.Validate(); err != nil {
		return bad("invalid_envelope", "limits")
	}
	if err := e.ProviderConfig.Validate(); err != nil {
		return bad("invalid_envelope", "config")
	}
	if e.ProviderConfig.PluginID != "workflow-plugin-crypto" || e.ProviderConfig.Version != "v2.0.0" {
		return bad("invalid_envelope", "profile")
	}
	chain := ""
	for _, c := range []string{"btc", "bch"} {
		if e.ProviderConfig.ProviderID == c+"-transaction-verifier-synthetic-v2" && e.ProviderConfig.ContractID == "crypto."+c+"-transaction-verifier.synthetic.v2" {
			chain = c
		}
	}
	if chain == "" {
		return bad("invalid_envelope", "profile")
	}
	if err := json.Unmarshal(e.Input, &in); err != nil {
		return bad("invalid_input", "type")
	}
	if in.Chain != "btc" && in.Chain != "bch" {
		return bad("invalid_input", "chain")
	}
	if in.Chain != chain {
		return bad("profile_mismatch", "chain")
	}
	if in.ExpectedOutputTotalSats != "0" || !lowerHex(in.ExpectedTxID, 64) || len(in.RawTransactionHex) == 0 || len(in.RawTransactionHex) > maxRaw*2 || len(in.RawTransactionHex)%2 != 0 || !lowerHex(in.RawTransactionHex, len(in.RawTransactionHex)) {
		return bad("invalid_input", "fields")
	}
	if _, err := hex.DecodeString(in.RawTransactionHex); err != nil {
		return bad("invalid_input", "hex")
	}
	return e, in, nil
}
