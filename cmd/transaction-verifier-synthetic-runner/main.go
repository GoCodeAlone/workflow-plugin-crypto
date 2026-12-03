package main

import (
	"context"
	"fmt"
	"os"

	"github.com/GoCodeAlone/workflow-plugin-crypto/internal/transactionverify"
)

func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "transaction-verifier: invalid_envelope")
		os.Exit(1)
	}
	os.Exit(transactionverify.Run(context.Background(), os.Stdin, os.Stdout, os.Stderr))
}
