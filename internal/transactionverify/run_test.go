package transactionverify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const descriptor = "{\"artifacts\":[\"transaction_verification.json\"]}\n"

func TestRunComputesTypedArtifact(t *testing.T) {
	var expected map[string]map[string]any
	if err := json.Unmarshal(fixture(t, "expected-results.json"), &expected); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"btc-a", "btc-b", "bch-a"} {
		t.Run(name, func(t *testing.T) {
			data := fixture(t, name+".envelope.json")
			t.Chdir(t.TempDir())
			var out, diagnostic bytes.Buffer
			if code := Run(context.Background(), bytes.NewReader(data), &out, &diagnostic); code != 0 {
				t.Fatalf("real Run exit=%d stderr=%q", code, diagnostic.String())
			}
			if out.String() != descriptor || diagnostic.Len() != 0 {
				t.Fatal("machine descriptor/diagnostic boundary")
			}
			b, err := os.ReadFile(ArtifactName)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if json.Unmarshal(b, &got) != nil || !reflect.DeepEqual(got, expected[name]) {
				t.Fatal("actual artifact differs from exact typed oracle")
			}
			if len(b) > 65536 {
				t.Fatal("artifact cap")
			}
			entries, err := os.ReadDir(".")
			if err != nil || len(entries) != 1 || entries[0].Name() != ArtifactName {
				t.Fatal("owned temporary residue")
			}
		})
	}
}

func TestRunRejectsBeforeOutput(t *testing.T) {
	data := fixture(t, "btc-a.envelope.json")
	for _, c := range []struct {
		name     string
		mutate   func([]byte) []byte
		category string
	}{
		{"invalid", func([]byte) []byte { return []byte(`{"PRIVATE_PAYLOAD":1}`) }, "invalid_envelope"},
		{"expectation", func([]byte) []byte { return fixture(t, "reject-expectation.envelope.json") }, "expectation_mismatch"},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := c.mutate(data)
			if !json.Valid(body) {
				t.Fatal("this control must be valid JSON with an invalid field or expectation")
			}
			t.Chdir(t.TempDir())
			var out, diagnostic bytes.Buffer
			if code := Run(context.Background(), bytes.NewReader(body), &out, &diagnostic); code != 1 || out.Len() != 0 || diagnostic.String() != "transaction-verifier: "+c.category+"\n" {
				t.Fatal("bounded failure contract")
			}
			entries, _ := os.ReadDir(".")
			if len(entries) != 0 {
				t.Fatal("failed input created output")
			}
		})
	}
}

func TestRunCanceledAndNilIO(t *testing.T) {
	data := fixture(t, "btc-a.envelope.json")
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, diag bytes.Buffer
	if Run(ctx, bytes.NewReader(data), &out, &diag) != 1 || out.Len() != 0 || diag.String() != "transaction-verifier: canceled\n" {
		t.Fatal("pre-canceled work accepted")
	}
	if Run(nil, nil, nil, nil) != 1 {
		t.Fatal("nil IO must fail without panic")
	}
}

type brokenFile struct {
	io.WriteCloser
	mode string
}

func (f brokenFile) Write(b []byte) (int, error) {
	if f.mode == "write" {
		return 0, errors.New("DO_NOT_LEAK_FILE_ERROR")
	}
	if f.mode == "short" {
		return 0, nil
	}
	return f.WriteCloser.Write(b)
}
func (f brokenFile) Close() error {
	err := f.WriteCloser.Close()
	if f.mode == "close" {
		return errors.New("DO_NOT_LEAK_CLOSE_ERROR")
	}
	return err
}

func TestRunFileWriteAndCloseFailures(t *testing.T) {
	data := fixture(t, "btc-a.envelope.json")
	for _, mode := range []string{"create", "write", "short", "close"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			p := newPublisher(root)
			original := p.create
			p.create = func(name string) (io.WriteCloser, error) {
				if mode == "create" {
					return nil, errors.New("DO_NOT_LEAK_CREATE_ERROR")
				}
				f, err := original(name)
				if err != nil {
					return nil, err
				}
				return brokenFile{f, mode}, nil
			}
			var out, diag bytes.Buffer
			if runWithPublisher(context.Background(), bytes.NewReader(data), &out, &diag, p) != 1 || out.Len() != 0 || diag.String() != "transaction-verifier: output_failure\n" {
				t.Fatal("failed file operation accepted/leaked")
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 0 {
				t.Fatal("owned partial output was not cleaned")
			}
		})
	}
}

type brokenDescriptor struct {
	b     bytes.Buffer
	short bool
}

func (w *brokenDescriptor) Write(b []byte) (int, error) {
	n := len(b) / 2
	w.b.Write(b[:n])
	if w.short {
		return n, nil
	}
	return n, errors.New("DO_NOT_LEAK_DESCRIPTOR_ERROR")
}

func TestRunDescriptorFailureIsNotSuccess(t *testing.T) {
	data := fixture(t, "btc-a.envelope.json")
	for _, short := range []bool{false, true} {
		t.Run(map[bool]string{false: "error", true: "short"}[short], func(t *testing.T) {
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			p := newPublisher(root)
			out := &brokenDescriptor{short: short}
			var diag bytes.Buffer
			if runWithPublisher(context.Background(), bytes.NewReader(data), out, &diag, p) != 1 || out.b.Len() == 0 || diag.String() != "transaction-verifier: output_failure\n" {
				t.Fatal("late descriptor failure accepted")
			}
			if _, err := os.Stat(filepath.Join(dir, ArtifactName)); !os.IsNotExist(err) {
				t.Fatal("new owned orphan cleanup did not occur")
			}
		})
	}
}

type cancelWriter struct {
	cancel context.CancelFunc
	bytes.Buffer
}

func (w *cancelWriter) Write(b []byte) (int, error) {
	n, err := w.Buffer.Write(b)
	w.cancel()
	return n, err
}
func TestRunCancellationAfterAdvertisementRemainsFailure(t *testing.T) {
	data := fixture(t, "btc-a.envelope.json")
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := &cancelWriter{cancel: cancel}
	var diag bytes.Buffer
	if Run(ctx, bytes.NewReader(data), out, &diag) != 1 || out.String() != descriptor || diag.String() != "transaction-verifier: canceled\n" {
		t.Fatal("completed advertisement confused with process success")
	}
}

func TestPublishExistingAndFailedResidue(t *testing.T) {
	data := fixture(t, "btc-a.envelope.json")
	for _, kind := range []string{"regular", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "prior-output")
			sentinel := []byte("prior failed attempt evidence")
			if kind == "regular" {
				target = filepath.Join(dir, ArtifactName)
			}
			if err := os.WriteFile(target, sentinel, 0o600); err != nil {
				t.Fatal(err)
			}
			if kind == "symlink" {
				if err := os.Symlink(target, filepath.Join(dir, ArtifactName)); err != nil {
					if runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) || strings.Contains(strings.ToLower(err.Error()), "privilege")) {
						t.Skip("Windows symlink fixture privilege unavailable; symlink behavior unqualified")
					}
					t.Fatal(err)
				}
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			var out, diag bytes.Buffer
			if runWithPublisher(context.Background(), bytes.NewReader(data), &out, &diag, newPublisher(root)) != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "output_failure") {
				t.Fatal("residue accepted")
			}
			b, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(b, sentinel) {
				t.Fatal("pre-existing evidence overwritten/deleted")
			}
		})
	}
}

func TestPublishConcurrentNoReplace(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p := newPublisher(root)
	original := p.create
	sentinel := []byte("arrived after precheck")
	p.create = func(name string) (io.WriteCloser, error) {
		f, err := original(name)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, ArtifactName), sentinel, 0o600)
		}
		return f, err
	}
	cleanup, err := p.publish(context.Background(), []byte("synthetic artifact\n"))
	if cleanup != nil {
		defer cleanup()
	}
	failureIs(t, err, "output_failure", "")
	b, err := os.ReadFile(filepath.Join(dir, ArtifactName))
	if err != nil || !bytes.Equal(b, sentinel) {
		t.Fatal("atomic no-replace guard failed")
	}
}
