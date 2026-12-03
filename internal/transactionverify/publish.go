package transactionverify

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
)

type publisher struct {
	root   *os.Root
	create func(string) (io.WriteCloser, error)
}

func newPublisher(root *os.Root) *publisher {
	return &publisher{root: root, create: func(name string) (io.WriteCloser, error) {
		return root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	}}
}
func (p *publisher) publish(ctx context.Context, data []byte) (func(), error) {
	fail := func() (func(), error) { return nil, reject("output_failure", "publish") }
	if err := ctx.Err(); err != nil {
		return nil, reject("canceled", "context")
	}
	if _, err := p.root.Lstat(ArtifactName); err == nil || !errors.Is(err, os.ErrNotExist) {
		return fail()
	}
	name := ".transaction-verification-" + rand.Text()
	f, err := p.create(name)
	if err != nil || f == nil {
		if f != nil {
			_ = f.Close()
			_ = p.root.Remove(name)
		}
		return fail()
	}
	defer p.root.Remove(name)
	n, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || n != len(data) || closeErr != nil {
		return fail()
	}
	if err := ctx.Err(); err != nil {
		return nil, reject("canceled", "context")
	}
	// Same-root hard-link publication is atomic and refuses an existing name.
	// There is deliberately no overwrite-capable rename fallback.
	if err := p.root.Link(name, ArtifactName); err != nil {
		return fail()
	}
	cleanup := func() { _ = p.root.Remove(ArtifactName) }
	if err := p.root.Remove(name); err != nil {
		cleanup()
		return fail()
	}
	return cleanup, nil
}
