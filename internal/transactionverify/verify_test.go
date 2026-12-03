package transactionverify

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"testing"
)

func inputFixture(t *testing.T, name string) input {
	t.Helper()
	_, in, err := decodeEnvelope(bytes.NewReader(fixture(t, name+".envelope.json")))
	if err != nil {
		t.Fatal(err)
	}
	return in
}
func expectedTxID(raw []byte) string {
	a := sha256.Sum256(raw)
	b := sha256.Sum256(a[:])
	for l, r := 0, len(b)-1; l < r; l, r = l+1, r-1 {
		b[l], b[r] = b[r], b[l]
	}
	return hex.EncodeToString(b[:])
}
func TestVerifySyntheticVectors(t *testing.T) {
	var expected map[string]map[string]any
	if err := json.Unmarshal(fixture(t, "expected-results.json"), &expected); err != nil {
		t.Fatal(err)
	}
	var hashes []string
	for _, name := range []string{"btc-a", "btc-b", "bch-a"} {
		in := inputFixture(t, name)
		got, err := verify(in)
		if err != nil {
			t.Fatalf("%s: real verifier should compute result: %v", name, err)
		}
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err = json.Unmarshal(b, &fields); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(fields, expected[name]) {
			t.Fatalf("computed result differs from exact typed oracle for %s", name)
		}
		hashes = append(hashes, got.ComputedTxID)
	}
	if hashes[0] == hashes[1] || hashes[0] != hashes[2] {
		t.Fatal("nonce variation or selected context incorrectly changes byte-derived txid")
	}
}

func TestVerifySyntheticRejectsUnsupportedShape(t *testing.T) {
	in := inputFixture(t, "btc-a")
	base, err := hex.DecodeString(in.RawTransactionHex)
	if err != nil {
		t.Fatal(err)
	}
	clone := func() []byte { return append([]byte(nil), base...) }
	change := func(pos int, b byte) []byte { x := clone(); x[pos] = b; return x }
	splice := func(start, end int, b []byte) []byte {
		x := append([]byte(nil), base[:start]...)
		x = append(x, b...)
		return append(x, base[end:]...)
	}
	inputRecord := base[5:92]
	outputRecord := base[93:149]
	inputZero := splice(4, 92, []byte{0})
	inputTwo := append([]byte{2}, inputRecord...)
	inputTwo = append(inputTwo, inputRecord...)
	inputTwo = splice(4, 92, inputTwo)
	outputZero := splice(92, 149, []byte{0})
	outputTwo := append([]byte{2}, outputRecord...)
	outputTwo = append(outputTwo, outputRecord...)
	outputTwo = splice(92, 149, outputTwo)
	prefix := change(43, 'W')
	prefix[104] = 'W'
	inputPush := splice(42, 42, []byte{0x4c})
	inputPush[41] = 47
	outputPush := splice(103, 103, []byte{0x4c})
	outputPush[101] = 48
	cases := []struct {
		name, reason string
		raw          []byte
	}{
		{"version", "version", change(0, 2)},
		{"input_zero", "input_count", inputZero}, {"input_two", "input_count", inputTwo},
		{"output_zero", "output_count", outputZero}, {"output_two", "output_count", outputTwo},
		{"prevout", "prevout", change(5, 1)}, {"index", "index", change(37, 0xfe)},
		{"sequence", "sequence", change(88, 0xfe)}, {"prefix", "prefix", prefix},
		{"nonce", "nonce", change(133, 1)},
		{"input_push", "input_script", inputPush}, {"output_push", "output_script", outputPush},
		{"op_return", "output_script", change(102, 0)}, {"value", "value", change(93, 1)},
		{"lock_time", "lock_time", change(149, 1)}, {"trailing", "trailing", append(clone(), 0)},
		{"noncanonical_count", "compact_size", splice(4, 5, []byte{0xfd, 1, 0})},
		{"noncanonical_input_length", "compact_size", splice(41, 42, []byte{0xfd, 46, 0})},
		{"noncanonical_output_length", "compact_size", splice(101, 102, []byte{0xfd, 47, 0})},
		{"truncated", "bounds", base[:20]},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bad := in
			bad.RawTransactionHex = hex.EncodeToString(c.raw)
			bad.ExpectedTxID = expectedTxID(c.raw)
			_, err := verify(bad)
			failureIs(t, err, "unsupported_input", c.reason)
		})
	}
}

func TestVerifySyntheticExpectationMismatch(t *testing.T) {
	_, in, err := decodeEnvelope(bytes.NewReader(fixture(t, "reject-expectation.envelope.json")))
	if err != nil {
		t.Fatal(err)
	}
	_, err = verify(in)
	failureIs(t, err, "expectation_mismatch", "txid")
}

func TestVerifySyntheticDecodeBounds(t *testing.T) {
	for _, raw := range []string{"", "a", "zz", string(bytes.Repeat([]byte("00"), maxRaw+1))} {
		in := inputFixture(t, "btc-a")
		in.RawTransactionHex = raw
		_, err := verify(in)
		failureIs(t, err, "invalid_input", "")
	}
}
