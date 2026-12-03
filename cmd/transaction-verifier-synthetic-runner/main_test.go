package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func testdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "transactionverify", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestExecutableSynthetic(t *testing.T) {
	buildDir := t.TempDir()
	bin := filepath.Join(buildDir, "transaction-verifier-synthetic-runner")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-mod=readonly", "-trimpath", "-o", bin, ".")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("exact command build: %v\n%s", err, b)
	}
	var table struct {
		Cases []struct {
			Name     string `json:"name"`
			File     string `json:"file"`
			Exit     int    `json:"future_expected_exit"`
			Result   string `json:"expected_result_key"`
			Category string `json:"future_stderr_category"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(testdata(t, "cases.json"), &table); err != nil || len(table.Cases) != 8 {
		t.Fatal("fixture case table")
	}
	var expected map[string]map[string]any
	if err := json.Unmarshal(testdata(t, "expected-results.json"), &expected); err != nil {
		t.Fatal(err)
	}
	for _, c := range table.Cases {
		t.Run(c.Name, func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin)
			cmd.Dir = dir
			cmd.Env = []string{"GOMAXPROCS=2"}
			cmd.Stdin = bytes.NewReader(testdata(t, c.File))
			var out, diag bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &diag
			err := cmd.Run()
			code := 0
			if err != nil {
				var e *exec.ExitError
				if !errors.As(err, &e) {
					t.Fatal(err)
				}
				code = e.ExitCode()
			}
			if ctx.Err() != nil || code != c.Exit || out.Len() > 256 || diag.Len() > 128 {
				t.Fatalf("bounded real process exit=%d expected=%d stderr=%q", code, c.Exit, diag.String())
			}
			if c.Exit != 0 {
				if out.Len() != 0 || diag.String() != "transaction-verifier: "+c.Category+"\n" {
					t.Fatal("real rejection/diagnostic contract")
				}
				entries, err := os.ReadDir(dir)
				if err != nil || len(entries) != 0 {
					t.Fatal("rejected input produced files")
				}
				return
			}
			if out.String() != string(testdata(t, "expected-descriptor.json")) || diag.Len() != 0 {
				t.Fatal("real descriptor boundary")
			}
			artifact := filepath.Join(dir, "transaction_verification.json")
			info, err := os.Lstat(artifact)
			if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
				t.Fatal("real artifact policy")
			}
			b, err := os.ReadFile(artifact)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if json.Unmarshal(b, &got) != nil || !reflect.DeepEqual(got, expected[c.Result]) {
				t.Fatal("real computed artifact typed result")
			}
			h := sha256.Sum256(b)
			t.Logf("actual component case=%s bytes=%d sha256=%s", c.Name, len(b), hex.EncodeToString(h[:]))
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != "transaction_verification.json" {
				t.Fatal("real process residue")
			}
		})
	}
	t.Run("unexpected_arguments", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "--unexpected")
		cmd.Dir = t.TempDir()
		cmd.Env = []string{"GOMAXPROCS=2"}
		cmd.Stdin = bytes.NewReader(testdata(t, "btc-a.envelope.json"))
		var out, diag bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &diag
		err := cmd.Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || out.Len() != 0 || diag.String() != "transaction-verifier: invalid_envelope\n" {
			t.Fatal("machine entrypoint must reject unexpected arguments")
		}
	})
}
