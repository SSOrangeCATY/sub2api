// Package transferadmission fences authenticated Sub2API relay requests during
// an opt-in Ptcrys handoff. Outside handoff mode it does not open a connection.
package transferadmission

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/lib/pq"
)

type admissionKey struct{}

type lease struct {
	refs   atomic.Int32
	unlock func()
}

func (h *lease) release() {
	if h.refs.Add(-1) == 0 {
		h.unlock()
	}
}
func getLease(ctx context.Context) *lease {
	if ctx == nil {
		return nil
	}
	held, _ := ctx.Value(admissionKey{}).(*lease)
	return held
}

// Retain keeps the same PostgreSQL shared lock through the final asynchronous
// callback. Invoke before the parent request returns; releasing either handle
// cannot drop the other reference. The returned cleanup is idempotent.
func Retain(ctx context.Context) func() {
	h := getLease(ctx)
	if h == nil {
		return func() {}
	}
	for {
		n := h.refs.Load()
		if n <= 0 {
			return func() {}
		}
		if h.refs.CompareAndSwap(n, n+1) {
			var once sync.Once
			return func() { once.Do(h.release) }
		}
	}
}

var ErrUnavailable = errors.New("relay admission unavailable during account transfer")

var pool struct {
	once sync.Once
	db   *sql.DB
}

func discard(conn *sql.Conn) {
	// A timeout on a session-level lock or unlock has an unknown outcome. Do
	// not return a potentially still-locked physical connection to the pool.
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	_ = conn.Close()
}

// Held lets usage writers finish inline before the shared lock is released.
// It must be checked on the original request context, not worker contexts.
func Held(ctx context.Context) bool {
	h := getLease(ctx)
	return h != nil && h.refs.Load() > 0
}

// Acquire obtains a session lock on a direct connection to the same writable
// PostgreSQL DB that owns the fence. This is for API Key relay traffic only;
// a supported detached job can explicitly retain it past the HTTP response.
func Acquire(parent context.Context, userID int64) (context.Context, func(), error) {
	mode := os.Getenv("PTCRYS_RELAY_ADMISSION_MODE")
	if mode == "" {
		return parent, func() {}, nil
	}
	if mode != "legacy" || userID <= 0 {
		return parent, nil, ErrUnavailable
	}
	pool.once.Do(func() {
		dsn := os.Getenv("PTCRYS_RELAY_ADMISSION_DSN")
		if dsn == "" {
			return
		}
		var err error
		pool.db, err = sql.Open("postgres", dsn)
		if err != nil {
			return
		}
		pool.db.SetMaxOpenConns(64)
		pool.db.SetMaxIdleConns(8)
		pool.db.SetConnMaxIdleTime(time.Minute)
	})
	if pool.db == nil {
		return parent, nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	conn, err := pool.db.Conn(ctx)
	if err != nil {
		return parent, nil, ErrUnavailable
	}
	var locked bool
	err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock_shared(ptcrys_cutover.relay_admission_key($1::bigint))`, userID).Scan(&locked)
	if err != nil {
		discard(conn)
		return parent, nil, ErrUnavailable
	}
	if !locked {
		_ = conn.Close()
		return parent, nil, ErrUnavailable
	}
	var unlocked sync.Once
	release := func() {
		unlocked.Do(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var released bool
			if err := conn.QueryRowContext(ctx, `SELECT pg_advisory_unlock_shared(ptcrys_cutover.relay_admission_key($1::bigint))`, userID).Scan(&released); err != nil || !released {
				discard(conn)
				return
			}
			_ = conn.Close()
		})
	}
	var allowed bool
	err = conn.QueryRowContext(ctx, `SELECT ptcrys_cutover.legacy_relay_allowed($1::bigint)`, userID).Scan(&allowed)
	if err != nil || !allowed {
		release()
		return parent, nil, ErrUnavailable
	}
	h := &lease{unlock: release}
	h.refs.Store(1)
	var parentOnce sync.Once
	return context.WithValue(parent, admissionKey{}, h), func() { parentOnce.Do(h.release) }, nil
}
