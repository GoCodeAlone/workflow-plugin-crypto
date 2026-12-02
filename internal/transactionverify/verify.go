package transactionverify

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"
)

type claims struct {
	Broadcast bool `json:"broadcast_performed"`
	Inclusion bool `json:"chain_inclusion_checked"`
	Consensus bool `json:"consensus_script_validation"`
	Payment   bool `json:"payment_performed"`
	Reward    bool `json:"protocol_native_reward_proof"`
	Signing   bool `json:"signing_performed"`
}
type result struct {
	Chain              string `json:"chain"`
	Claims             claims `json:"claims"`
	ComputedTxID       string `json:"computed_txid"`
	ExpectedTxID       string `json:"expected_txid"`
	InputCount         int    `json:"input_count"`
	LockTime           int    `json:"lock_time"`
	Mode               string `json:"mode"`
	OutputCount        int    `json:"output_count"`
	RawSHA256          string `json:"raw_transaction_sha256"`
	SchemaVersion      string `json:"schema_version"`
	Status             string `json:"status"`
	Total              string `json:"total_output_sats"`
	TransactionVersion int    `json:"transaction_version"`
	VerificationKind   string `json:"verification_kind"`
}

const syntheticPrefix = "workflow-crypto-synthetic-v2:"

type cursor struct {
	b      []byte
	offset int
}

func (c *cursor) take(n int) ([]byte, error) {
	if n < 0 || n > len(c.b)-c.offset {
		return nil, reject("unsupported_input", "bounds")
	}
	b := c.b[c.offset : c.offset+n]
	c.offset += n
	return b, nil
}

// The only permitted counts/lengths fit in a single CompactSize byte. No
// extended spelling is canonical for any value supported by this grammar.
func (c *cursor) compact() (byte, error) {
	b, err := c.take(1)
	if err != nil {
		return 0, err
	}
	if b[0] >= 0xfd {
		return 0, reject("unsupported_input", "compact_size")
	}
	return b[0], nil
}
func hasSyntheticPrefix(b []byte) bool { return bytes.Equal(b, []byte(syntheticPrefix)) }
func scriptNonce(script []byte, output bool) ([]byte, error) {
	offset := 1
	reason := "input_script"
	if output {
		offset = 2
		reason = "output_script"
	}
	if len(script) != offset+len(syntheticPrefix)+16 || script[offset-1] != 45 || (output && script[0] != 0x6a) {
		return nil, reject("unsupported_input", reason)
	}
	if !hasSyntheticPrefix(script[offset : offset+len(syntheticPrefix)]) {
		return nil, reject("unsupported_input", "prefix")
	}
	return script[offset+len(syntheticPrefix):], nil
}

func verify(in input) (result, error) {
	var out result
	bad := func(reason string) (result, error) { return out, reject("unsupported_input", reason) }
	if len(in.RawTransactionHex) == 0 || len(in.RawTransactionHex) > maxRaw*2 || len(in.RawTransactionHex)%2 != 0 || !lowerHex(in.RawTransactionHex, len(in.RawTransactionHex)) {
		return out, reject("invalid_input", "raw_bounds")
	}
	raw, err := hex.DecodeString(in.RawTransactionHex)
	if err != nil {
		return out, reject("invalid_input", "hex")
	}
	c := cursor{b: raw}
	b, err := c.take(4)
	if err != nil {
		return out, err
	}
	if binary.LittleEndian.Uint32(b) != 1 {
		return bad("version")
	}
	n, err := c.compact()
	if err != nil {
		return out, err
	}
	if n != 1 {
		return bad("input_count")
	}
	b, err = c.take(32)
	if err != nil {
		return out, err
	}
	if !bytes.Equal(b, make([]byte, 32)) {
		return bad("prevout")
	}
	b, err = c.take(4)
	if err != nil {
		return out, err
	}
	if binary.LittleEndian.Uint32(b) != 0xffffffff {
		return bad("index")
	}
	n, err = c.compact()
	if err != nil {
		return out, err
	}
	if n != 46 {
		return bad("input_script")
	}
	b, err = c.take(int(n))
	if err != nil {
		return out, err
	}
	nonce, err := scriptNonce(b, false)
	if err != nil {
		return out, err
	}
	b, err = c.take(4)
	if err != nil {
		return out, err
	}
	if binary.LittleEndian.Uint32(b) != 0xffffffff {
		return bad("sequence")
	}
	n, err = c.compact()
	if err != nil {
		return out, err
	}
	if n != 1 {
		return bad("output_count")
	}
	b, err = c.take(8)
	if err != nil {
		return out, err
	}
	value := binary.LittleEndian.Uint64(b)
	if value != 0 {
		return bad("value")
	}
	n, err = c.compact()
	if err != nil {
		return out, err
	}
	if n != 47 {
		return bad("output_script")
	}
	b, err = c.take(int(n))
	if err != nil {
		return out, err
	}
	outputNonce, err := scriptNonce(b, true)
	if err != nil {
		return out, err
	}
	if !bytes.Equal(nonce, outputNonce) {
		return bad("nonce")
	}
	b, err = c.take(4)
	if err != nil {
		return out, err
	}
	if binary.LittleEndian.Uint32(b) != 0 {
		return bad("lock_time")
	}
	if c.offset != len(raw) {
		return bad("trailing")
	}
	first := sha256.Sum256(raw)
	second := sha256.Sum256(first[:])
	for l, r := 0, len(second)-1; l < r; l, r = l+1, r-1 {
		second[l], second[r] = second[r], second[l]
	}
	txid := hex.EncodeToString(second[:])
	if txid != in.ExpectedTxID {
		return out, reject("expectation_mismatch", "txid")
	}
	// Exactly one output was parsed. A single uint64-to-decimal conversion has
	// no summation overflow and never passes through a floating-point value.
	total := strconv.FormatUint(value, 10)
	if total != in.ExpectedOutputTotalSats {
		return out, reject("expectation_mismatch", "total")
	}
	out = result{Chain: in.Chain, ComputedTxID: txid, ExpectedTxID: in.ExpectedTxID, InputCount: 1, Mode: "synthetic-only", OutputCount: 1, RawSHA256: "sha256:" + hex.EncodeToString(first[:]), SchemaVersion: "crypto.transaction-verifier.result/v2", Status: "verified_synthetic", Total: total, TransactionVersion: 1, VerificationKind: "legacy-bitcoin-family-txid-and-accounting"}
	if err := out.validate(); err != nil {
		return result{}, err
	}
	return out, nil
}

func (r result) validate() error {
	if (r.Chain != "btc" && r.Chain != "bch") || r.SchemaVersion != "crypto.transaction-verifier.result/v2" || r.Status != "verified_synthetic" || r.Mode != "synthetic-only" || r.VerificationKind != "legacy-bitcoin-family-txid-and-accounting" ||
		r.InputCount != 1 || r.OutputCount != 1 || r.TransactionVersion != 1 || r.LockTime != 0 || r.Total != "0" || r.Claims != (claims{}) ||
		!strings.HasPrefix(r.RawSHA256, "sha256:") || !lowerHex(strings.TrimPrefix(r.RawSHA256, "sha256:"), 64) || !lowerHex(r.ComputedTxID, 64) || !lowerHex(r.ExpectedTxID, 64) || r.ComputedTxID != r.ExpectedTxID {
		return reject("output_failure", "result_validation")
	}
	return nil
}
