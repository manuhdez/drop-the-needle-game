package http

import (
	"sync"
	"time"

	"github.com/labstack/echo/v4"

	"drop-the-needle/backend/internal/game"
)

type rateWindow struct {
	count int
	reset time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rateWindow
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{buckets: map[string]*rateWindow{}}
}

func (rl *rateLimiter) allow(key string, limit int, window time.Duration) (bool, int) {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if len(rl.buckets) > 4096 {
		for bucketKey, bucket := range rl.buckets {
			if !now.Before(bucket.reset) {
				delete(rl.buckets, bucketKey)
			}
		}
	}

	bucket, ok := rl.buckets[key]
	if !ok || !now.Before(bucket.reset) {
		rl.buckets[key] = &rateWindow{count: 1, reset: now.Add(window)}
		return true, 0
	}
	if bucket.count >= limit {
		retry := int(bucket.reset.Sub(now).Seconds())
		if retry < 1 {
			retry = 1
		}
		return false, retry
	}
	bucket.count++
	return true, 0
}

// limit applies a per-IP fixed-window rate limit to a route.
func (s *Server) limit(kind string, limit int, window time.Duration) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			ip := c.RealIP()
			if ip == "" {
				ip = c.Request().RemoteAddr
			}
			if ok, retry := s.limiter.allow(kind+":"+ip, limit, window); !ok {
				return writeGameError(c, &game.Error{
					Code:       "rate_limited",
					Message:    "Too many requests. Please wait a moment and try again.",
					RetryAfter: retry,
				})
			}
			return next(c)
		}
	}
}
