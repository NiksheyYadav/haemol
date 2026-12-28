// Package auth hashes passwords and limits how often one source can try.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	memKiB  = 19 * 1024 // OWASP minimum profile: 19 MiB, 2 passes, 1 lane
	passes  = 2
	lanes   = 1
	keyLen  = 32
	saltLen = 16
)

// Hash returns an argon2id hash string.
func Hash(pw string) string {
	salt := make([]byte, saltLen)
	rand.Read(salt)
	key := argon2.IDKey([]byte(pw), salt, passes, memKiB, lanes, keyLen)
	return fmt.Sprintf("argon2id$%d$%d$%d$%s$%s", memKiB, passes, lanes, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// Verify checks a password against a hash from Hash.
func Verify(pw, enc string) bool {
	p := strings.Split(enc, "$")
	if len(p) != 6 || p[0] != "argon2id" {
		return false
	}
	var m, t uint32
	var li int
	fmt.Sscanf(p[1], "%d", &m)
	fmt.Sscanf(p[2], "%d", &t)
	fmt.Sscanf(p[3], "%d", &li)
	salt, e1 := base64.RawStdEncoding.DecodeString(p[4])
	want, e2 := base64.RawStdEncoding.DecodeString(p[5])
	if e1 != nil || e2 != nil || m == 0 || t == 0 || li <= 0 || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, uint8(li), uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// ValidPassword enforces a basic length rule.
func ValidPassword(pw string) error {
	if len(pw) < 10 {
		return errors.New("Password must be at least 10 characters.")
	}
	if len(pw) > 200 {
		return errors.New("Password is too long.")
	}
	return nil
}

// Limiter is a small in-memory sliding window counter. Valid because we run one replica.
type Limiter struct {
	mu     sync.Mutex
	window time.Duration
	max    int
	hits   map[string][]time.Time
}

// NewLimiter allows max hits per key inside window.
func NewLimiter(window time.Duration, max int) *Limiter {
	return &Limiter{window: window, max: max, hits: map[string][]time.Time{}}
}

// Allow records one hit for key and says whether it is within the limit.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cut := now.Add(-l.window)
	h := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cut) {
			h = append(h, t)
		}
	}
	if len(h) >= l.max {
		l.hits[key] = h
		return false
	}
	l.hits[key] = append(h, now)
	if len(l.hits) > 50000 { // keep memory bounded
		for k, v := range l.hits {
			if len(v) == 0 || v[len(v)-1].Before(cut) {
				delete(l.hits, k)
			}
		}
	}
	return true
}
