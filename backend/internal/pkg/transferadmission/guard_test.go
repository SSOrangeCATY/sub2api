package transferadmission

import (
	"context"
	"sync/atomic"
	"testing"
)

func TestDetachedImageWorkRetainsLeasePastHTTP202(t *testing.T) {
	var releases atomic.Int32
	h := &lease{unlock: func() { releases.Add(1) }}
	h.refs.Store(1)
	parent, cancel := context.WithCancel(context.WithValue(context.Background(), admissionKey{}, h))
	detached := context.WithoutCancel(parent)
	finish := Retain(detached)
	cancel()
	h.release() // server has returned the Accepted response
	if releases.Load() != 0 || !Held(detached) {
		t.Fatal("wallet ownership proof ended before asynchronous completion")
	}
	finish()
	finish()
	if releases.Load() != 1 || Held(detached) {
		t.Fatal("asynchronous release not idempotent")
	}
	Retain(detached)()
	if releases.Load() != 1 {
		t.Fatal("cannot resurrect a completed lease")
	}
	Retain(context.Background())()
}
