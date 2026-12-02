# Offline synthetic transaction component

`transaction-verifier-synthetic-runner` is a machine component for a deliberately
inert BTC/BCH-shaped test grammar. It does not contact a chain, validate consensus,
confirm a payment, sign, broadcast, or earn a reward. It is not installed,
registered, packaged, or advertised by the existing catalog. Existing providers
and defaults are unchanged.

## Local invocation

Start at this repository's root. Use a verified compatible Go toolchain and an
already authenticated module cache matching the unchanged `go.sum`. This example
uses only checked-in synthetic inputs, a new private workspace and no network.
It is a development build, not a release or host-admission procedure.

```sh
(
  set -eu
  component_source=$(pwd -P)
  component_tmp=$(mktemp -d)
  chmod 700 "$component_tmp"
  printf 'Owned output directory: %s\n' "$component_tmp"
  GOTOOLCHAIN=local GOPROXY=off GOWORK=off go build -mod=readonly -trimpath \
    -o "$component_tmp/transaction-verifier-synthetic-runner" \
    ./cmd/transaction-verifier-synthetic-runner
  mkdir -m 700 "$component_tmp/work"
  component_status=0
  (
    cd "$component_tmp/work" || exit 1
    "$component_tmp/transaction-verifier-synthetic-runner" \
      < "$component_source/internal/transactionverify/testdata/btc-a.envelope.json" \
      > "$component_tmp/descriptor.json" 2> "$component_tmp/diagnostics.log"
  ) || component_status=$?
  printf 'Synthetic invocation exit=%s; files retained in %s\n' \
    "$component_status" "$component_tmp"
  exit "$component_status"
)
```

Check the actual exit status before reading the artifact. The expected successful
stdout descriptor is `{"artifacts":["transaction_verification.json"]}` followed by
a newline. The actual domain result is in
`$component_tmp/work/transaction_verification.json`; it has status
`verified_synthetic` and mode `synthetic-only`. The sample task/lease/config labels
are unregistered fixture labels, not signed receipts. Files named `expected-*`
are test oracles, never observed output and never copied by the component.

The subshell stops on setup/build failures, guards its directory change, and
reports invocation failure separately. Use the printed owned directory path;
keep it while inspecting the result. Remove only that exact directory when no
longer needed. Do not rerun inside the same workspace:
an existing canonical output is a failure, including residue from a failed run.

## Input, result and descriptor contracts

- One `compute.v1alpha1` dynamic-provider envelope on stdin; provider workload,
  nonempty task/lease labels, exact synthetic-v2 provider/contract/version and
  `verify_transaction`. Existing public `ProviderConfig` and resource-limit
  validation applies. This is shape/binding validation, not authentication.
- Input fields are `chain`, `raw_transaction_hex`, `expected_txid` and
  `expected_output_total_sats` (decimal string `0`). Input chain must match the
  separately selected BTC/BCH profile. Shared serialization does not prove chain
  provenance. Nonempty envelope environment data is rejected; no domain paths,
  URLs, credentials, commands or mode switches are supported.
- Maximum envelope 65,536 bytes, maximum decoded raw input 2,048 bytes; only the
  exact 153-byte inert grammar is accepted. Duplicate decoded JSON member names
  (including escaped equivalents), unknown members, invalid types and multiple
  documents are rejected. Structural input errors precede identity checks.
- The grammar fixes version 1, one null-prevout input, final sequence, one
  zero-valued OP_RETURN output and lock time 0. Both scripts contain the same
  `workflow-crypto-synthetic-v2:` prefix and exactly 16 nonce bytes. No other
  scripts, counts, values, witness or trailing bytes are accepted.
- Txid is recomputed by double SHA-256 and reversal. Raw SHA-256 and decimal
  output accounting are computed from parsed bytes. Changing the nonce changes
  the byte-derived hashes; no preset expected verdict is copied into output.
- Result is `transaction_verification.json`, application/json, maximum 65,536
  bytes. All inclusion/consensus/signing/broadcast/payment/reward claims are false.
  Exact schema assets are `schemas/transaction-verifier-synthetic-v2.*.schema.json`.
  Input/result schema SHA-256 values are respectively
  `156e8602c917318df3a2152b6df9cd04515027af09f5245b6ccb79394d5dc6b4`
  and `ff865d09d1ac3715b0f6c38aba1ab9c723e52aecbb167740abe47560ad3bd368`.
- Stdout contains only the machine artifact descriptor. Stderr contains at most
  one fixed diagnostic category. Unexpected command arguments are rejected;
  there is no human CLI, probe or alternate request-file mode.

## Failure and ownership limits

Run in a fresh private workspace that the invocation exclusively owns. The
component anchors output to that directory, rejects existing output/symlinks,
creates a private temporary file and publishes without replacing another name.
Unsupported filesystem operations fail closed; there is no rename fallback.
It is not a custody fence against arbitrary concurrent writers.

Exit zero requires a validated result, owned artifact publication and a complete
descriptor write. File publication and stdout are not one atomic operation.
Cancellation or a late output failure returns nonzero, even if a file or partial
or complete descriptor remains. Cleanup is best effort for newly owned files;
failure is not resumable success and never triggers an automatic retry.

The input/output byte bounds are enforced here. Resource limits in the envelope
are validated, not enforced as CPU/memory/egress/process isolation by this
component. A caller/host must bound blocking I/O and process lifetime. No packet
isolation or other-OS runtime qualification is implied.

Local exit zero plus a typed artifact is only component success. Actual customer
acceptance additionally requires the expected artifact policy, independently
verified bytes/digest, and matching generic accepted-success task/proof/artifact
correlation for the intended attempt. Failed or uncertain attempts cannot supply
a success result, even if their files upload. This component neither fabricates
that proof nor implements Compute delivery or Workflow consumer adoption.

## Focused qualification

With owned caches and the authenticated pinned dependencies available:

```sh
GOTOOLCHAIN=local GOPROXY=off GOWORK=off GOMAXPROCS=2 \
  go test -mod=readonly -race -p 2 -count=1 -timeout=90s \
  ./internal/transactionverify ./cmd/transaction-verifier-synthetic-runner
```

The command test builds and invokes the actual executable in private workspaces,
compares actual typed artifacts and descriptor, and rejects the inert negative
fixtures. Unit tests mediate only I/O failures at real writer/filesystem seams.
They do not mock the verifier or manufacture a signed proof. Windows may lack the
privilege to create a symlink test fixture; an explicit skip is unqualified
coverage, not successful symlink acceptance. Packaging, catalog loading, other
platforms, hosted worker/proof delivery and external Workflow use remain separate
qualification work.
