package middleware

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

// Sign-in protection that only counts failed attempts.
//
// A client is locked out of a sign-in endpoint after LOGIN_FAILURE_LIMIT
// failed attempts for the same account from the same IP, or after
// LOGIN_FAILURE_IP_LIMIT failed attempts of any account from that IP. The
// lock lasts LOGIN_FAILURE_LOCK_SECONDS after the most recent failure, and a
// successful sign-in clears the account counter. Successful and ordinary
// requests are never limited, so schools that share one public IP are not
// blocked by normal use.

const (
	loginFailureLockedMessage = "Too many failed sign-in attempts. Please try again in {{minutes}} minutes."
	loginFailurePeekBytes     = 4096
)

type loginFailureStore interface {
	// get returns the current failure count and the remaining lock time.
	get(ctx context.Context, key string) (int, time.Duration, error)
	// fail records one failure and (re)starts the lock window.
	fail(ctx context.Context, key string, window time.Duration) error
	reset(ctx context.Context, key string) error
}

type memoryLoginFailureStore struct {
	mu      sync.Mutex
	entries map[string]memoryLoginFailureEntry
}

type memoryLoginFailureEntry struct {
	count   int
	expires time.Time
}

func newMemoryLoginFailureStore() *memoryLoginFailureStore {
	return &memoryLoginFailureStore{entries: map[string]memoryLoginFailureEntry{}}
}

func (s *memoryLoginFailureStore) get(_ context.Context, key string) (int, time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[key]
	if !ok {
		return 0, 0, nil
	}
	remaining := time.Until(entry.expires)
	if remaining <= 0 {
		delete(s.entries, key)
		return 0, 0, nil
	}
	return entry.count, remaining, nil
}

func (s *memoryLoginFailureStore) fail(_ context.Context, key string, window time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	entry := s.entries[key]
	if now.After(entry.expires) {
		entry.count = 0
	}
	entry.count++
	entry.expires = now.Add(window)
	s.entries[key] = entry
	// Drop expired entries so the map cannot grow without bound.
	if len(s.entries) > 10000 {
		for k, v := range s.entries {
			if now.After(v.expires) {
				delete(s.entries, k)
			}
		}
	}
	return nil
}

func (s *memoryLoginFailureStore) reset(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)
	return nil
}

type redisLoginFailureStore struct{}

func (redisLoginFailureStore) get(ctx context.Context, key string) (int, time.Duration, error) {
	value, err := common.RDB.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return 0, 0, nil
		}
		return 0, 0, err
	}
	count, _ := strconv.Atoi(value)
	ttl, err := common.RDB.TTL(ctx, key).Result()
	if err != nil {
		return 0, 0, err
	}
	return count, ttl, nil
}

func (redisLoginFailureStore) fail(ctx context.Context, key string, window time.Duration) error {
	pipe := common.RDB.TxPipeline()
	pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, window)
	_, err := pipe.Exec(ctx)
	return err
}

func (redisLoginFailureStore) reset(ctx context.Context, key string) error {
	return common.RDB.Del(ctx, key).Err()
}

var (
	loginFailureStoreOnce   sync.Once
	sharedLoginFailureStore loginFailureStore
)

func defaultLoginFailureStore() loginFailureStore {
	loginFailureStoreOnce.Do(func() {
		if common.RedisEnabled && common.RDB != nil {
			sharedLoginFailureStore = redisLoginFailureStore{}
		} else {
			sharedLoginFailureStore = newMemoryLoginFailureStore()
		}
	})
	return sharedLoginFailureStore
}

// peekWriter keeps the first bytes of the response so the guard can tell
// whether the sign-in succeeded.
type peekWriter struct {
	gin.ResponseWriter
	peek bytes.Buffer
}

func (w *peekWriter) Write(data []byte) (int, error) {
	if room := loginFailurePeekBytes - w.peek.Len(); room > 0 {
		if len(data) < room {
			room = len(data)
		}
		w.peek.Write(data[:room])
	}
	return w.ResponseWriter.Write(data)
}

func (w *peekWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

type loginOutcome int

const (
	loginOutcomeUnknown loginOutcome = iota
	loginOutcomeSuccess
	loginOutcomeFailure
)

func loginResult(status int, body []byte) loginOutcome {
	if status >= 500 || status == 429 {
		return loginOutcomeUnknown
	}
	var parsed struct {
		Success *bool `json:"success"`
	}
	if err := common.Unmarshal(body, &parsed); err != nil || parsed.Success == nil {
		if status >= 400 {
			return loginOutcomeFailure
		}
		return loginOutcomeUnknown
	}
	if *parsed.Success {
		return loginOutcomeSuccess
	}
	return loginOutcomeFailure
}

// LoginFailureGuard locks a sign-in endpoint for a client only after repeated
// failed attempts. Limits come from LOGIN_FAILURE_LIMIT (default 5),
// LOGIN_FAILURE_IP_LIMIT (default 30) and LOGIN_FAILURE_LOCK_SECONDS
// (default 300); a limit of 0 disables that check.
func LoginFailureGuard() gin.HandlerFunc {
	return loginFailureGuard(
		defaultLoginFailureStore(),
		common.GetEnvOrDefault("LOGIN_FAILURE_LIMIT", 5),
		common.GetEnvOrDefault("LOGIN_FAILURE_IP_LIMIT", 30),
		time.Duration(common.GetEnvOrDefault("LOGIN_FAILURE_LOCK_SECONDS", 300))*time.Second,
	)
}

func loginFailureGuard(store loginFailureStore, accountLimit int, ipLimit int, lock time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if (accountLimit <= 0 && ipLimit <= 0) || lock <= 0 {
			c.Next()
			return
		}
		ctx := c.Request.Context()
		ip := c.ClientIP()
		var request struct {
			Username string `json:"username"`
		}
		_ = common.UnmarshalBodyReusable(c, &request) // the handler validates the body
		subject := strings.ToLower(strings.TrimSpace(request.Username))
		if subject == "" {
			subject = c.FullPath()
		}
		accountKey := "LF:a:" + ip + "|" + subject
		ipKey := "LF:i:" + ip

		for _, check := range []struct {
			key   string
			limit int
		}{{accountKey, accountLimit}, {ipKey, ipLimit}} {
			if check.limit <= 0 {
				continue
			}
			count, remaining, err := store.get(ctx, check.key)
			if err != nil {
				// Fail open: a storage problem must not lock everyone out.
				logger.LogError(ctx, common.LogText("login failure guard read failed: %v", err))
				continue
			}
			if count >= check.limit {
				minutes := int(math.Ceil(remaining.Minutes()))
				if minutes < 1 {
					minutes = 1
				}
				c.Header("Retry-After", strconv.Itoa(int(math.Ceil(remaining.Seconds()))))
				common.ApiErrorT(c, loginFailureLockedMessage, map[string]any{"minutes": minutes})
				c.Abort()
				return
			}
		}

		writer := &peekWriter{ResponseWriter: c.Writer}
		c.Writer = writer
		c.Next()

		switch loginResult(writer.Status(), writer.peek.Bytes()) {
		case loginOutcomeFailure:
			for _, key := range []string{accountKey, ipKey} {
				if err := store.fail(ctx, key, lock); err != nil {
					logger.LogError(ctx, common.LogText("login failure guard write failed: %v", err))
				}
			}
			common.SysLog(fmt.Sprintf("sign-in failed: ip=%s path=%s", ip, c.FullPath()))
		case loginOutcomeSuccess:
			if err := store.reset(ctx, accountKey); err != nil {
				logger.LogError(ctx, common.LogText("login failure guard reset failed: %v", err))
			}
		}
	}
}
