package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newLoginGuardEngine(store loginFailureStore, accountLimit, ipLimit int, lock time.Duration) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/login", loginFailureGuard(store, accountLimit, ipLimit, lock), func(c *gin.Context) {
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		_ = c.ShouldBindJSON(&body)
		if body.Password == "right" {
			c.JSON(http.StatusOK, gin.H{"success": true})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "wrong"})
	})
	return engine
}

func loginAttempt(t *testing.T, engine *gin.Engine, ip, user, password string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"username":"`+user+`","password":"`+password+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	var out map[string]any
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func TestLoginFailureGuardLocksOnlyAfterRepeatedFailures(t *testing.T) {
	engine := newLoginGuardEngine(newMemoryLoginFailureStore(), 3, 100, time.Minute)
	for i := 0; i < 3; i++ {
		require.Equal(t, "wrong", loginAttempt(t, engine, "10.0.0.1", "teacher", "bad")["message"])
	}
	locked := loginAttempt(t, engine, "10.0.0.1", "teacher", "right")
	require.Equal(t, false, locked["success"])
	require.Equal(t, loginFailureLockedMessage, locked["message_key"])

	// Another account on the same IP and the same account on another IP are not locked.
	require.Equal(t, true, loginAttempt(t, engine, "10.0.0.1", "other", "right")["success"])
	require.Equal(t, true, loginAttempt(t, engine, "10.0.0.2", "teacher", "right")["success"])
}

func TestLoginFailureGuardSuccessResetsAccountCounter(t *testing.T) {
	engine := newLoginGuardEngine(newMemoryLoginFailureStore(), 3, 100, time.Minute)
	loginAttempt(t, engine, "10.0.0.1", "teacher", "bad")
	loginAttempt(t, engine, "10.0.0.1", "teacher", "bad")
	require.Equal(t, true, loginAttempt(t, engine, "10.0.0.1", "teacher", "right")["success"])
	loginAttempt(t, engine, "10.0.0.1", "teacher", "bad")
	loginAttempt(t, engine, "10.0.0.1", "teacher", "bad")
	require.Equal(t, true, loginAttempt(t, engine, "10.0.0.1", "teacher", "right")["success"])
}

func TestLoginFailureGuardSuccessfulSignInsAreNeverLimited(t *testing.T) {
	engine := newLoginGuardEngine(newMemoryLoginFailureStore(), 3, 5, time.Minute)
	for i := 0; i < 50; i++ {
		require.Equal(t, true, loginAttempt(t, engine, "10.0.0.1", "teacher", "right")["success"])
	}
}

func TestLoginFailureGuardIPLimitAcrossAccounts(t *testing.T) {
	engine := newLoginGuardEngine(newMemoryLoginFailureStore(), 100, 4, time.Minute)
	for i := 0; i < 4; i++ {
		loginAttempt(t, engine, "10.0.0.9", "user"+string(rune('a'+i)), "bad")
	}
	require.Equal(t, loginFailureLockedMessage, loginAttempt(t, engine, "10.0.0.9", "fresh", "right")["message_key"])
	require.Equal(t, true, loginAttempt(t, engine, "10.0.0.10", "fresh", "right")["success"])
}

func TestLoginFailureGuardLockExpires(t *testing.T) {
	engine := newLoginGuardEngine(newMemoryLoginFailureStore(), 1, 100, 50*time.Millisecond)
	loginAttempt(t, engine, "10.0.0.1", "teacher", "bad")
	require.Equal(t, loginFailureLockedMessage, loginAttempt(t, engine, "10.0.0.1", "teacher", "right")["message_key"])
	time.Sleep(80 * time.Millisecond)
	require.Equal(t, true, loginAttempt(t, engine, "10.0.0.1", "teacher", "right")["success"])
}
