// Package transactionverify implements only an inert synthetic transaction
// component. It does not confirm chain inclusion, consensus, or payment.
package transactionverify

import (
	"encoding/json"

	"github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
)

const (
	ArtifactName = "transaction_verification.json"
	maxEnvelope  = 65536
	maxRaw       = 2048
)

type failure struct{ category, reason string }

func (e *failure) Error() string           { return e.category }
func reject(category, reason string) error { return &failure{category, reason} }

type envelope struct {
	ProtocolVersion string                  `json:"protocol_version"`
	TaskID          string                  `json:"task_id"`
	LeaseID         string                  `json:"lease_id"`
	WorkloadKind    protocol.WorkloadKind   `json:"workload_kind"`
	ProviderConfig  protocol.ProviderConfig `json:"provider_config"`
	Operation       string                  `json:"operation"`
	Input           json.RawMessage         `json:"input"`
	Env             map[string]string       `json:"env,omitempty"`
	Limits          protocol.ResourceLimits `json:"limits,omitzero"`
}

type input struct {
	Chain                   string `json:"chain"`
	RawTransactionHex       string `json:"raw_transaction_hex"`
	ExpectedTxID            string `json:"expected_txid"`
	ExpectedOutputTotalSats string `json:"expected_output_total_sats"`
}
