//go:build ignore

// Run explicitly from this example's module; see README.md.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/GoCodeAlone/modular"
	"github.com/GoCodeAlone/workflow/module"
)

const artifactName = "transaction_verification.json"
const offlineURL = "https://synthetic.invalid/" + artifactName
const fixtureSHA256 = "043aeda968833e0564f29a6f8d2216dea93234a7ed6f59e6b44bdebcab6be69a"

type offlineClient struct{ client *http.Client }

func (c *offlineClient) Client() *http.Client { return c.client }
func (c *offlineClient) BaseURL() string      { return "" }

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: offline-consumer <owned-synthetic-result-directory>")
		os.Exit(2)
	}
	pc, err := consumeFixture(context.Background(), os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "offline-consumer: input or pipeline rejected")
		os.Exit(1)
	}
	out, ok := pc.StepOutputs["handoff"]
	if !ok {
		fmt.Fprintln(os.Stderr, "offline-consumer: downstream handoff missing")
		os.Exit(1)
	}
	fmt.Printf("offline-consumer status=%s mode=%s total_output_sats=%s\n",
		out["status"], out["mode"], out["total_output_sats"])
}

func loadFixture(dir string) ([]byte, error) {
	path := filepath.Join(dir, artifactName)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 747 {
		return nil, errors.New("expected an ordinary 747-byte synthetic result")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	body, readErr := io.ReadAll(io.LimitReader(f, 748))
	closeErr := f.Close()
	if readErr != nil || closeErr != nil {
		return nil, errors.Join(readErr, closeErr)
	}
	if len(body) != 747 || fmt.Sprintf("%x", sha256.Sum256(body)) != fixtureSHA256 {
		return nil, errors.New("synthetic fixture digest mismatch")
	}
	return body, nil
}

// consumeFixture is the CLI path. Freeze the single checked read as an immutable
// string; the transport never reopens the source or retains a mutable byte slice.
func consumeFixture(ctx context.Context, dir string) (*module.PipelineContext, error) {
	body, err := loadFixture(dir)
	if err != nil {
		return nil, err
	}
	return consume(ctx, string(body), http.StatusOK)
}

type offlineReply struct {
	payload string
	status  int
}

func (reply offlineReply) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.URL.String() != offlineURL {
		return nil, errors.New("unsupported offline request")
	}
	return &http.Response{
		StatusCode:    reply.status,
		Status:        fmt.Sprintf("%d %s", reply.status, http.StatusText(reply.status)),
		Header:        http.Header{"Content-Type": []string{"application/json"}},
		Body:          io.NopCloser(strings.NewReader(reply.payload)),
		ContentLength: int64(len(reply.payload)),
		Request:       req,
	}, nil
}

// consume uses the released factories and Pipeline.Execute. Its inert transport
// exposes only the supplied immutable payload; no file or network is read.
func consume(ctx context.Context, payload string, status int) (*module.PipelineContext, error) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := modular.NewStdApplication(nil, logger)
	client := &http.Client{
		Transport: offlineReply{payload: payload, status: status},
		Timeout:   2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not supported")
		},
	}
	if err := app.RegisterService("offline-memory", &offlineClient{client: client}); err != nil {
		return nil, err
	}
	read, err := module.NewHTTPCallStepFactory()("read", map[string]any{
		"url": offlineURL, "client": "offline-memory",
		"method": "GET", "timeout": "2s", "error_on_status": true,
	}, app)
	if err != nil {
		return nil, err
	}
	steps := []module.PipelineStep{read}
	checks := []struct{ name, field, value, next string }{
		{"reply", "steps.read.status_code", "200", "status"},
		{"status", "steps.read.body.status", "verified_synthetic", "mode"},
		{"mode", "steps.read.body.mode", "synthetic-only", "schema"},
		{"schema", "steps.read.body.schema_version", "crypto.transaction-verifier.result/v2", "handoff"},
	}
	for _, check := range checks {
		step, err := module.NewConditionalStepFactory()(check.name, map[string]any{
			"field": check.field, "routes": map[string]any{check.value: check.next},
		}, app)
		if err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	handoff, err := module.NewSetStepFactory()("handoff", map[string]any{
		"values": map[string]any{
			"status":            "{{ .steps.read.body.status }}",
			"mode":              "{{ .steps.read.body.mode }}",
			"total_output_sats": "{{ .steps.read.body.total_output_sats }}",
		},
	}, app)
	if err != nil {
		return nil, err
	}
	steps = append(steps, handoff)
	p := &module.Pipeline{
		Name: "offline-synthetic-transaction", Steps: steps,
		OnError: module.ErrorStrategyStop, Timeout: 2 * time.Second,
		StrictTemplates: true, Logger: logger,
	}
	return p.Execute(ctx, nil)
}
