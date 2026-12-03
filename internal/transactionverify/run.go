package transactionverify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// Run is the machine component entrypoint. It is never a chain/payment oracle.
func Run(ctx context.Context, in io.Reader, stdout, stderr io.Writer) int {
	root, err := os.OpenRoot(".")
	if err != nil {
		return report(stderr, reject("output_failure", "workspace"))
	}
	defer root.Close()
	return runWithPublisher(ctx, in, stdout, stderr, newPublisher(root))
}

func report(stderr io.Writer, err error) int {
	category := "output_failure"
	var f *failure
	if errors.As(err, &f) {
		switch f.category {
		case "invalid_envelope", "invalid_input", "unsupported_input", "profile_mismatch", "expectation_mismatch", "output_failure", "canceled":
			category = f.category
		}
	}
	if stderr != nil {
		_, _ = fmt.Fprintln(stderr, "transaction-verifier:", category)
	}
	return 1
}

func runWithPublisher(ctx context.Context, in io.Reader, stdout, stderr io.Writer, p *publisher) int {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return report(stderr, reject("canceled", "context"))
	}
	if stdout == nil {
		return report(stderr, reject("output_failure", "stdout"))
	}
	_, request, err := decodeEnvelope(in)
	if err != nil {
		return report(stderr, err)
	}
	if err := ctx.Err(); err != nil {
		return report(stderr, reject("canceled", "context"))
	}
	doc, err := verify(request)
	if err != nil {
		return report(stderr, err)
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return report(stderr, reject("output_failure", "encode"))
	}
	b = append(b, '\n')
	if len(b) > 65536 {
		return report(stderr, reject("output_failure", "cap"))
	}
	cleanup, err := p.publish(ctx, b)
	if err != nil {
		return report(stderr, err)
	}
	success := false
	defer func() {
		if !success {
			cleanup()
		}
	}()
	if err := ctx.Err(); err != nil {
		return report(stderr, reject("canceled", "context"))
	}
	frame, err := json.Marshal(struct {
		Artifacts []string `json:"artifacts"`
	}{[]string{ArtifactName}})
	if err != nil {
		return report(stderr, reject("output_failure", "descriptor"))
	}
	frame = append(frame, '\n')
	n, err := stdout.Write(frame)
	if err != nil || n != len(frame) {
		return report(stderr, reject("output_failure", "descriptor"))
	}
	if err := ctx.Err(); err != nil {
		return report(stderr, reject("canceled", "context"))
	}
	success = true
	return 0
}
