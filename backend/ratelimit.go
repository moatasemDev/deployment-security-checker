package main

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// --- Per-IP token-bucket rate limiter (in-memory, single process) ---

type tokenBucket struct {
	tokens float64
	last   time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
}

const (
	rateBurst     = 10.0
	ratePerSecond = 1.0 / 3.0
)

func newRateLimiter() *rateLimiter {
	return &rateLimiter{buckets: make(map[string]*tokenBucket)}
}

func (rl *rateLimiter) allow(ip string, now time.Time) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	b, ok := rl.buckets[ip]
	if !ok {
		rl.buckets[ip] = &tokenBucket{tokens: rateBurst - 1, last: now}
		rl.sweepLocked(now)
		return true
	}
	elapsed := now.Sub(b.last).Seconds()
	b.tokens += elapsed * ratePerSecond
	if b.tokens > rateBurst {
		b.tokens = rateBurst
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (rl *rateLimiter) sweepLocked(now time.Time) {
	if len(rl.buckets) < 512 {
		return
	}
	for ip, b := range rl.buckets {
		if now.Sub(b.last) > 10*time.Minute {
			delete(rl.buckets, ip)
		}
	}
}

var requestLimiter = newRateLimiter()

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// --- Global AI concurrency gate ---

type aiGateType struct {
	sem chan struct{}
}

func newAIGate(capacity int) *aiGateType {
	return &aiGateType{sem: make(chan struct{}, capacity)}
}

func (g *aiGateType) tryAcquire() bool {
	select {
	case g.sem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (g *aiGateType) release() {
	<-g.sem
}

var aiGate = newAIGate(4)

var _ = strings.TrimSpace // reserved for future header parsing
