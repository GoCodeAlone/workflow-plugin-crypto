# Offline Workflow consumer example

This Go API example consumes the actual local synthetic producer file through
released Workflow v0.74.1 HTTPClient resolution, step.http_call JSON parsing,
conditional steps, Pipeline.Execute and downstream SetStep. Its inert in-memory
transport returns the checked bytes; it never connects to a network or reopens
the file. This is not a Compute download or a wfctl YAML configuration.

The example is based on Crypto source
`7bbe2a74070e70467821b6ea93f2d18d46f073b6` and Workflow v0.74.1
(`9054059542a1ca1b89a06cf85cdf6cebd519c2f1`). Its nested `go.mod` selects the 128
public module versions recorded in `selected-modules.txt`, with checksums in
`go.sum`. No source replacements are used. This preserves Crypto's parent
Workflow v0.62.0 dependency and minimal example. The Go files retain an ignore
build tag and are run/tested explicitly; ordinary parent repository tests do not
run this separate module.

## Prepare and run offline

First follow [the component's local invocation](../../docs/synthetic-transaction-component.md#local-invocation)
with the shipped btc-a envelope and a fresh private workspace. Require exit zero
and the complete descriptor. Use that invocation's actual output, never a copied
expected-result test oracle. Set `SYNTHETIC_ARTIFACT_DIR` to its absolute owned work
directory. The example requires the ordinary 747-byte
`transaction_verification.json` with SHA-256
`043aeda968833e0564f29a6f8d2216dea93234a7ed6f59e6b44bdebcab6be69a`.
Keep that directory exclusively owned and unchanged during the checked read.
The example is not a custody fence against another writer.

Use a verified local Go 1.27.4 compiler and a prepopulated, checksum-verified
private module cache. Set `GOMODCACHE` to that cache and `GOCACHE`/`GOTMPDIR` to
owned empty directories, all using absolute paths. No dependency acquisition is
part of this recipe. Missing cache data, missing checksums, replacement modules,
or a changed selected module list stop execution. Provision the exact public
dependencies separately under your normal dependency policy if necessary; do
not change the pins or disable checksum verification to make the recipe pass.

Run this block from the Crypto repository root:

```sh
(
  set -eu
  : "${SYNTHETIC_ARTIFACT_DIR:?fresh owned producer work directory required}"
  : "${GOMODCACHE:?verified private offline module cache required}"
  : "${GOCACHE:?owned build cache required}"
  : "${GOTMPDIR:?owned temporary directory required}"
  export SYNTHETIC_ARTIFACT_DIR GOMODCACHE GOCACHE GOTMPDIR
  export GOTOOLCHAIN=local GOPROXY=off GOWORK=off GOENV=off GOAUTH=off
  export GOMAXPROCS=2 LC_ALL=C
  export GOPRIVATE= GONOPROXY= GONOSUMDB= GOINSECURE=
  export GOVCS='*:off' GOSUMDB=sum.golang.org
  export GOFLAGS='-mod=readonly -p=2'
  cd examples/offline-transaction-consumer
  test "$(go env GOVERSION)" = go1.27.4
  check_dir=$(mktemp -d "$GOTMPDIR/offline-consumer.XXXXXX")
  trap 'rm -rf "$check_dir"' EXIT
  go list -mod=readonly -deps -test \
    -f '{{with .Module}}{{if .Replace}}REPLACEMENT {{.Path}}{{else if .Version}}{{.Path}} {{.Version}}{{end}}{{end}}' \
    main.go main_test.go >"$check_dir/modules.raw"
  sed '/^$/d' "$check_dir/modules.raw" >"$check_dir/modules.nonempty"
  sort -u "$check_dir/modules.nonempty" >"$check_dir/selected-modules.txt"
  cmp selected-modules.txt "$check_dir/selected-modules.txt"
  go run -mod=readonly main.go "$SYNTHETIC_ARTIFACT_DIR"
  go test -mod=readonly -p 2 -count=1 -timeout=60s -v main.go main_test.go
  go test -mod=readonly -race -p 2 -count=1 -timeout=60s -v main.go main_test.go
)
```

The selected module list has SHA-256
`420190cb063b337b6345c5d65651ffc8c40984ec50b506a993cd10607ec03c2b`.
The preflight compares the full sorted list, so a change fails before the CLI or
tests execute. The caller owns its caches and original producer workspace;
the recipe removes its module-list temporary directory and test-owned fixture
files are removed by testing.T.TempDir.

Success prints parsed synthetic status, mode and total_output_sats values.
The five leaf cases cover success, a changed non-success status, HTTP 404,
same-size CLI input corruption, and preservation of a checked immutable snapshot.
The downstream negative tests deliberately bypass the CLI digest gate. The
snapshot test exercises the checked-read/string/pipeline composition; it does
not simulate a competing writer during the CLI's read.

This example-local graph is the reproducible route qualified here. Running from
the unchanged stock Workflow SDK module graph remains unverified; it selects
different dependencies. Parsing and these conditions are not complete schema
validation. No Compute admission, signed proof, callback, customer authority,
packet-isolation, chain/payment confirmation, hosted CI or deployment acceptance
is established. A future Compute-delivered consumer must bind accepted
task/proof/attempt identity, artifact policy/schema, authorized retrieval, and
independently verified bytes, size and digest before consumption.
