package controller

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const cindyTestVerifier = "test-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"

func cindyTestChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func setupCindyAuthTest(t *testing.T) *model.User {
	t.Helper()
	t.Setenv("CINDY_DESKTOP_AUTH_ENABLED", "true")
	db := setupTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	user := &model.User{Username: "cindy_a", Password: "unused-hash", DisplayName: "A", Status: common.UserStatusEnabled, Group: "default", Quota: 1000, Role: common.RoleCommonUser}
	require.NoError(t, db.Create(user).Error)
	cindyCodes.Lock()
	cindyCodes.grants = map[string]*cindyCodeGrant{}
	cindyCodes.Unlock()
	return user
}

func approveCindyTest(t *testing.T, userID int, redirectURI string) string {
	t.Helper()
	body := cindyAuthRequest{
		ResponseType: "code", ClientId: "cindy-desktop", RedirectUri: redirectURI,
		State: "state-0123456789abcdef", CodeChallenge: cindyTestChallenge(cindyTestVerifier),
		CodeChallengeMethod: "S256", DeviceName: "Test Mac", Approve: true,
	}
	ctx, recorder := newAuthenticatedContext(t, http.MethodPost, "/api/cindy/authorize", body, userID)
	CindyAuthorizeDecision(ctx)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var response struct {
		Data struct {
			RedirectTo string `json:"redirect_to"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	target, err := url.Parse(response.Data.RedirectTo)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:53682", target.Host)
	assert.Equal(t, "state-0123456789abcdef", target.Query().Get("state"))
	require.NotEmpty(t, target.Query().Get("code"))
	return target.Query().Get("code")
}

func exchangeCindyTest(t *testing.T, code string, verifier string, redirectURI string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	form := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"cindy-desktop"},
		"code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirectURI},
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/cindy/token", strings.NewReader(form.Encode()))
	ctx.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	CindyExchangeToken(ctx)
	body := map[string]any{}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
	return recorder, body
}

func TestCindyRedirectURIOnlyAllowsLoopbackCallback(t *testing.T) {
	cases := map[string]bool{
		"http://127.0.0.1:53682/callback":          true,
		"http://localhost:53682/callback":          false,
		"https://127.0.0.1:53682/callback":         false,
		"http://192.0.2.10:53682/callback":         false,
		"http://127.0.0.1/callback":                false,
		"http://127.0.0.1:80/callback":             false,
		"http://127.0.0.1:053682/callback":         false,
		"http://127.0.0.1:53682/callback?x=1":      false,
		"http://127.0.0.1:53682/callback#x":        false,
		"http://127.0.0.1:53682/other":             false,
		"http://127.0.0.1:53682/%63allback":        false,
		"http://user@127.0.0.1:53682/callback":     false,
		"http://127.0.0.1.evil.com:53682/callback": false,
	}
	for raw, want := range cases {
		assert.Equal(t, want, isCindyLoopbackRedirect(raw), raw)
	}
}

func TestCindyAuthorizeRejectsInvalidRequestWithoutRedirect(t *testing.T) {
	user := setupCindyAuthTest(t)
	body := cindyAuthRequest{
		ResponseType: "code", ClientId: "cindy-desktop", RedirectUri: "http://evil.example/callback",
		State: "state-0123456789abcdef", CodeChallenge: cindyTestChallenge(cindyTestVerifier),
		CodeChallengeMethod: "S256", Approve: true,
	}
	ctx, recorder := newAuthenticatedContext(t, http.MethodPost, "/api/cindy/authorize", body, user.Id)
	CindyAuthorizeDecision(ctx)
	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), "redirect_to")

	body.RedirectUri = "http://127.0.0.1:53682/callback"
	body.CodeChallengeMethod = "plain"
	ctx, recorder = newAuthenticatedContext(t, http.MethodPost, "/api/cindy/authorize", body, user.Id)
	CindyAuthorizeDecision(ctx)
	assert.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestCindyCodeExchangeEnforcesPKCEAndSingleUse(t *testing.T) {
	user := setupCindyAuthTest(t)
	redirectURI := "http://127.0.0.1:53682/callback"

	// A wrong verifier is rejected and consumes the code.
	code := approveCindyTest(t, user.Id, redirectURI)
	recorder, body := exchangeCindyTest(t, code, cindyTestVerifier+"-wrong", redirectURI)
	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Equal(t, "invalid_grant", body["error"])
	recorder, body = exchangeCindyTest(t, code, cindyTestVerifier, redirectURI)
	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Equal(t, "invalid_grant", body["error"])

	// A mismatched redirect_uri is rejected.
	code = approveCindyTest(t, user.Id, redirectURI)
	recorder, body = exchangeCindyTest(t, code, cindyTestVerifier, "http://127.0.0.1:53683/callback")
	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Equal(t, "invalid_grant", body["error"])

	// The correct exchange issues a token bound to the approving user.
	code = approveCindyTest(t, user.Id, redirectURI)
	recorder, body = exchangeCindyTest(t, code, cindyTestVerifier, redirectURI)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	accessToken, _ := body["access_token"].(string)
	require.True(t, strings.HasPrefix(accessToken, "sk-"))
	var token model.Token
	require.NoError(t, model.DB.Where("user_id = ?", user.Id).First(&token).Error)
	assert.Equal(t, strings.TrimPrefix(accessToken, "sk-"), token.Key)
	assert.Equal(t, user.Id, token.UserId)
	assert.True(t, token.AllowUserQuotaQuery)
	assert.Equal(t, "", token.Group)
	assert.Greater(t, token.ExpiredTime, common.GetTimestamp())

	// Replaying the redeemed code is rejected and revokes the issued token.
	recorder, body = exchangeCindyTest(t, code, cindyTestVerifier, redirectURI)
	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Equal(t, "invalid_grant", body["error"])
	var remaining int64
	require.NoError(t, model.DB.Model(&model.Token{}).Where("user_id = ?", user.Id).Count(&remaining).Error)
	assert.Zero(t, remaining)
}

func TestCindyCodeExpires(t *testing.T) {
	user := setupCindyAuthTest(t)
	redirectURI := "http://127.0.0.1:53682/callback"
	code := approveCindyTest(t, user.Id, redirectURI)
	cindyCodes.Lock()
	cindyCodes.grants[cindyCodeHash(code)].expiresAt = time.Now().Add(-time.Second)
	cindyCodes.Unlock()
	recorder, body := exchangeCindyTest(t, code, cindyTestVerifier, redirectURI)
	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Equal(t, "invalid_grant", body["error"])
}
