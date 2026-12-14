package controller

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pointPoolTestEnv struct {
	admin    *model.User
	teacherA *model.User
	teacherB *model.User
	studentA *model.User
	studentB *model.User
}

func setupPointPoolTestEnv(t *testing.T) *pointPoolTestEnv {
	t.Helper()
	db := setupTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Log{}, &model.PointPool{}, &model.PointPoolClaim{}))

	createUser := func(username string, role int, quota int, used int) *model.User {
		u := &model.User{
			Username:    username,
			Password:    "unused-hash",
			DisplayName: username,
			Status:      common.UserStatusEnabled,
			Group:       "default",
			AffCode:     "aff_" + username,
			Role:        role,
			Quota:       quota,
			UsedQuota:   used,
		}
		require.NoError(t, db.Create(u).Error)
		return u
	}

	return &pointPoolTestEnv{
		admin:    createUser("admin_pool", common.RoleAdminUser, 1_000_000, 0),
		teacherA: createUser("teacher_a", common.RoleTeacherUser, 5_000_000, 200_000),
		teacherB: createUser("teacher_b", common.RoleTeacherUser, 2_000_000, 0),
		studentA: createUser("student_a", common.RoleCommonUser, 500_000, 100_000),
		studentB: createUser("student_b", common.RoleCommonUser, 0, 0),
	}
}

func callPoolHandler(t *testing.T, handler gin.HandlerFunc, method, path string, body any, user *model.User, params gin.Params) (int, map[string]any) {
	t.Helper()
	ctx, recorder := newAuthenticatedContext(t, method, path, body, user.Id)
	ctx.Set("role", user.Role)
	ctx.Set("username", user.Username)
	if len(params) > 0 {
		ctx.Params = params
	}
	handler(ctx)
	var resp map[string]any
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &resp), recorder.Body.String())
	return recorder.Code, resp
}

func TestPointPoolTeacherFundingAndRefund(t *testing.T) {
	env := setupPointPoolTestEnv(t)

	// Teacher cannot create a pool exceeding personal balance.
	_, resp := callPoolHandler(t, CreatePointPool, http.MethodPost, "/api/pool/", createPointPoolRequest{
		Name:         "Too Expensive Pool",
		TotalBudget:  10_000_000,
		PerUserQuota: 1_000_000,
	}, env.teacherA, nil)
	assert.False(t, resp["success"].(bool))

	// Teacher creates a $4.00 pool (2,000,000 quota), $1.00 per student (500,000).
	code, resp := callPoolHandler(t, CreatePointPool, http.MethodPost, "/api/pool/", createPointPoolRequest{
		Name:                  "Week 3 Prompt Lab",
		TotalBudget:           2_000_000,
		PerUserQuota:          500_000,
		Models:                "gpt-4o-mini,claude-sonnet",
		ReclaimClaimedOnClose: true,
	}, env.teacherA, nil)
	require.Equal(t, http.StatusOK, code)
	require.True(t, resp["success"].(bool), "%v", resp)

	data := resp["data"].(map[string]any)
	poolID := int(data["id"].(float64))
	claimCode := data["claim_code"].(string)
	require.NotEmpty(t, claimCode)

	// Teacher balance was debited atomically (5,000,000 -> 3,000,000).
	var reloadedTeacher model.User
	require.NoError(t, model.DB.First(&reloadedTeacher, env.teacherA.Id).Error)
	assert.Equal(t, 3_000_000, reloadedTeacher.Quota)

	// Teacher B cannot list Teacher A's pool or change its status.
	_, listB := callPoolHandler(t, ListPointPools, http.MethodGet, "/api/pool/", nil, env.teacherB, nil)
	require.True(t, listB["success"].(bool))
	assert.Empty(t, listB["data"])

	_, forbidResp := callPoolHandler(t, UpdatePointPoolStatus, http.MethodPatch, fmt.Sprintf("/api/pool/%d/status", poolID), updatePointPoolStatusRequest{
		Status: model.PointPoolStatusPaused,
	}, env.teacherB, gin.Params{{Key: "id", Value: fmt.Sprintf("%d", poolID)}})
	assert.False(t, forbidResp["success"].(bool))

	// Student A claims once -> succeeds and receives 500,000 quota.
	_, claimResp := callPoolHandler(t, ClaimPointPool, http.MethodPost, "/api/pool/claim", claimPointPoolRequest{
		Code: claimCode,
	}, env.studentA, nil)
	require.True(t, claimResp["success"].(bool), "%v", claimResp)

	var reloadedStudent model.User
	require.NoError(t, model.DB.First(&reloadedStudent, env.studentA.Id).Error)
	assert.Equal(t, 1_000_000, reloadedStudent.Quota)

	// Student A cannot claim the same pool a second time.
	_, dupResp := callPoolHandler(t, ClaimPointPool, http.MethodPost, "/api/pool/claim", claimPointPoolRequest{
		Code: claimCode,
	}, env.studentA, nil)
	assert.False(t, dupResp["success"].(bool))

	// Teacher A closes the pool. studentA claimed 500,000 but used none, so the
	// full $4 returns: unclaimed 1,500,000 + reclaimed 500,000 = 2,000,000 (3,000,000 -> 5,000,000).
	_, closeResp := callPoolHandler(t, UpdatePointPoolStatus, http.MethodPatch, fmt.Sprintf("/api/pool/%d/status", poolID), updatePointPoolStatusRequest{
		Status: model.PointPoolStatusClosed,
	}, env.teacherA, gin.Params{{Key: "id", Value: fmt.Sprintf("%d", poolID)}})
	require.True(t, closeResp["success"].(bool), "%v", closeResp)
	closeData := closeResp["data"].(map[string]any)
	assert.Equal(t, float64(2_000_000), closeData["refunded"])

	require.NoError(t, model.DB.First(&reloadedTeacher, env.teacherA.Id).Error)
	assert.Equal(t, 5_000_000, reloadedTeacher.Quota)

	// Student B cannot claim after pool is closed.
	_, closedClaimResp := callPoolHandler(t, ClaimPointPool, http.MethodPost, "/api/pool/claim", claimPointPoolRequest{
		Code: claimCode,
	}, env.studentB, nil)
	assert.False(t, closedClaimResp["success"].(bool))
}

func TestPointPoolScheduleWindowAndAdminPool(t *testing.T) {
	env := setupPointPoolTestEnv(t)

	// Admin pool does not debit admin's personal quota.
	_, resp := callPoolHandler(t, CreatePointPool, http.MethodPost, "/api/pool/", createPointPoolRequest{
		Name:            "School AI Workshop",
		TotalBudget:     5_000_000,
		PerUserQuota:    1_000_000,
		ScheduleEnabled: true,
		ScheduleDays:    "1,3,5",
		ScheduleStart:   "09:00",
		ScheduleEnd:     "12:00",
	}, env.admin, nil)
	require.True(t, resp["success"].(bool), "%v", resp)

	var reloadedAdmin model.User
	require.NoError(t, model.DB.First(&reloadedAdmin, env.admin.Id).Error)
	assert.Equal(t, 1_000_000, reloadedAdmin.Quota)

	poolID := int(resp["data"].(map[string]any)["id"].(float64))
	pool, err := model.GetPointPoolByID(poolID)
	require.NoError(t, err)

	// Monday 10:30 -> inside window
	monIn := time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local)
	assert.True(t, pool.IsClaimWindowOpen(monIn))

	// Monday 14:00 -> outside window
	monOut := time.Date(2026, 12, 14, 14, 0, 0, 0, time.Local)
	assert.False(t, pool.IsClaimWindowOpen(monOut))

	// Tuesday 10:30 -> outside window
	tueOut := time.Date(2026, 12, 15, 10, 30, 0, 0, time.Local)
	assert.False(t, pool.IsClaimWindowOpen(tueOut))

	// Direct claim outside window fails; inside window succeeds.
	_, _, err = model.ClaimPointPoolByCode(pool.ClaimCode, env.studentB.Id, env.studentB.Username, monOut)
	assert.ErrorIs(t, err, model.ErrPointPoolOutsideSchedule)

	_, granted, err := model.ClaimPointPoolByCode(pool.ClaimCode, env.studentB.Id, env.studentB.Username, monIn)
	require.NoError(t, err)
	assert.Equal(t, 1_000_000, granted)

	// Admin ledger reflects accurate totals.
	_, ledgerResp := callPoolHandler(t, GetSchoolLedger, http.MethodGet, "/api/pool/ledger", nil, env.admin, nil)
	require.True(t, ledgerResp["success"].(bool))
	ledger := ledgerResp["data"].(map[string]any)
	assert.Equal(t, float64(1), ledger["active_pool_count"])
	assert.Equal(t, float64(5_000_000), ledger["total_pool_budget"])
	assert.Equal(t, float64(1_000_000), ledger["total_pool_claimed"])
	assert.Equal(t, float64(4_000_000), ledger["total_pool_unclaimed"])
	assert.Equal(t, float64(2), ledger["teacher_count"])
	assert.Equal(t, float64(2), ledger["student_count"])
}

func TestPointPoolAnalyticsAndTeacherIsolation(t *testing.T) {
	env := setupPointPoolTestEnv(t)
	now := time.Now().Unix()

	// Teacher A creates a pool and Student A claims it.
	_, resp := callPoolHandler(t, CreatePointPool, http.MethodPost, "/api/pool/", createPointPoolRequest{
		Name:         "Analytics Lab",
		TotalBudget:  2_000_000,
		PerUserQuota: 500_000,
	}, env.teacherA, nil)
	require.True(t, resp["success"].(bool))
	poolID := int(resp["data"].(map[string]any)["id"].(float64))
	claimCode := resp["data"].(map[string]any)["claim_code"].(string)

	_, claimResp := callPoolHandler(t, ClaimPointPool, http.MethodPost, "/api/pool/claim", claimPointPoolRequest{
		Code: claimCode,
	}, env.studentA, nil)
	require.True(t, claimResp["success"].(bool))

	// Insert consume & error logs for Student A and an unrelated Student B.
	require.NoError(t, model.DB.Create(&model.Log{
		UserId:           env.studentA.Id,
		Username:         env.studentA.Username,
		CreatedAt:        now - 60,
		Type:             model.LogTypeConsume,
		PromptTokens:     1200,
		CompletionTokens: 300,
		Quota:            50_000,
		ModelName:        "gpt-4o-mini",
	}).Error)
	require.NoError(t, model.DB.Create(&model.Log{
		UserId:    env.studentA.Id,
		Username:  env.studentA.Username,
		CreatedAt: now - 30,
		Type:      model.LogTypeError,
		ModelName: "gpt-4o-mini",
	}).Error)
	require.NoError(t, model.DB.Create(&model.Log{
		UserId:           env.studentB.Id,
		Username:         env.studentB.Username,
		CreatedAt:        now - 20,
		Type:             model.LogTypeConsume,
		PromptTokens:     9000,
		CompletionTokens: 1000,
		Quota:            200_000,
		ModelName:        "gpt-4o-mini",
	}).Error)

	// Teacher A sees ONLY Student A usage (1200+300 tokens, 1 ok, 1 error), NOT Student B.
	analyticsA, err := model.GetPointPoolAnalytics(env.teacherA.Id, env.teacherA.Role, 0, 0, now-3600, now+60)
	require.NoError(t, err)
	assert.Equal(t, int64(1200), analyticsA.PromptTokens)
	assert.Equal(t, int64(300), analyticsA.CompletionTokens)
	assert.Equal(t, int64(1), analyticsA.SuccessRequests)
	assert.Equal(t, int64(1), analyticsA.ErrorRequests)
	assert.Equal(t, int64(50_000), analyticsA.ConsumedQuota)
	assert.Len(t, analyticsA.PeriodPools, 1)

	// Teacher B cannot query Teacher A pool.
	_, err = model.GetPointPoolAnalytics(env.teacherB.Id, env.teacherB.Role, poolID, 0, now-3600, now+60)
	assert.ErrorIs(t, err, model.ErrPointPoolForbidden)

	// Admin querying all pools sees combined school usage (Student A + Student B).
	analyticsAdmin, err := model.GetPointPoolAnalytics(env.admin.Id, env.admin.Role, 0, 0, now-3600, now+60)
	require.NoError(t, err)
	assert.Equal(t, int64(10200), analyticsAdmin.PromptTokens)
	assert.Equal(t, int64(1300), analyticsAdmin.CompletionTokens)
	assert.Equal(t, int64(2), analyticsAdmin.SuccessRequests)
	assert.Equal(t, int64(1), analyticsAdmin.ErrorRequests)
}

func TestAutoClosePointPoolOnExpiry(t *testing.T) {
	env := setupPointPoolTestEnv(t)

	pool := &model.PointPool{
		CreatorId:             env.teacherA.Id,
		CreatorRole:           env.teacherA.Role,
		CreatorName:           env.teacherA.Username,
		Name:                  "Auto Close Lab",
		TotalBudget:           2_000_000,
		PerUserQuota:          500_000,
		ExpiresAt:             time.Now().Add(time.Hour).Unix(),
		AutoCloseOnExpiry:     1,
		ReclaimClaimedOnClose: 1,
	}
	require.NoError(t, model.CreatePointPool(pool))

	var teacher model.User
	require.NoError(t, model.DB.First(&teacher, env.teacherA.Id).Error)
	require.Equal(t, 3_000_000, teacher.Quota)

	_, _, err := model.ClaimPointPoolByCode(pool.ClaimCode, env.studentA.Id, env.studentA.Username, time.Now())
	require.NoError(t, err)

	// Not yet expired: nothing closes.
	n, err := model.AutoCloseExpiredPointPools(10)
	require.NoError(t, err)
	assert.Equal(t, 0, n)

	// Simulate the class end time passing.
	require.NoError(t, model.DB.Model(&model.PointPool{}).Where("id = ?", pool.Id).
		Update("expires_at", time.Now().Add(-time.Minute).Unix()).Error)

	n, err = model.AutoCloseExpiredPointPools(10)
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	var closed model.PointPool
	require.NoError(t, model.DB.First(&closed, pool.Id).Error)
	assert.Equal(t, model.PointPoolStatusClosed, closed.Status)

	// Nobody used their claim, so the whole $4 comes back: unclaimed 1,500,000
	// plus studentA's reclaimed 500,000 grant. 3,000,000 + 2,000,000 = 5,000,000.
	require.NoError(t, model.DB.First(&teacher, env.teacherA.Id).Error)
	assert.Equal(t, 5_000_000, teacher.Quota)

	// studentA's unused grant (500,000) is reclaimed, leaving their original 500,000.
	var student model.User
	require.NoError(t, model.DB.First(&student, env.studentA.Id).Error)
	assert.Equal(t, 500_000, student.Quota)

	// Idempotent.
	n, err = model.AutoCloseExpiredPointPools(10)
	require.NoError(t, err)
	assert.Equal(t, 0, n)

	// A pool that did NOT opt in is left alone even when expired.
	manualPool := &model.PointPool{
		CreatorId:         env.teacherB.Id,
		CreatorRole:       env.teacherB.Role,
		CreatorName:       env.teacherB.Username,
		Name:              "Manual Pool",
		TotalBudget:       1_000_000,
		PerUserQuota:      500_000,
		ExpiresAt:         time.Now().Add(-time.Minute).Unix(),
		AutoCloseOnExpiry: 0,
	}
	require.NoError(t, model.CreatePointPool(manualPool))
	n, err = model.AutoCloseExpiredPointPools(10)
	require.NoError(t, err)
	assert.Equal(t, 0, n)
	var mp model.PointPool
	require.NoError(t, model.DB.First(&mp, manualPool.Id).Error)
	assert.Equal(t, model.PointPoolStatusActive, mp.Status)
}

func TestPointPoolReclaimsClaimedUnusedOnClose(t *testing.T) {
	env := setupPointPoolTestEnv(t)

	// Teacher funds a $4.00 pool (2,000,000), $2.00 per student (1,000,000).
	pool := &model.PointPool{
		CreatorId:             env.teacherA.Id,
		CreatorRole:           env.teacherA.Role,
		CreatorName:           env.teacherA.Username,
		Name:                  "Reclaim Lab",
		TotalBudget:           2_000_000,
		PerUserQuota:          1_000_000,
		ReclaimClaimedOnClose: 1,
	}
	require.NoError(t, model.CreatePointPool(pool))

	var teacher model.User
	require.NoError(t, model.DB.First(&teacher, env.teacherA.Id).Error)
	require.Equal(t, 3_000_000, teacher.Quota) // 5,000,000 - 2,000,000 funded

	// studentB starts with 0 quota (pool-only), claims 1,000,000.
	_, granted, err := model.ClaimPointPoolByCode(pool.ClaimCode, env.studentB.Id, env.studentB.Username, time.Now())
	require.NoError(t, err)
	require.Equal(t, 1_000_000, granted)

	// Student spends 300,000, leaving 700,000 unused.
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", env.studentB.Id).
		Update("quota", 700_000).Error)

	// Teacher closes the pool.
	_, refunded, err := model.UpdatePointPoolStatus(pool.Id, env.teacherA.Id, env.teacherA.Role, model.PointPoolStatusClosed)
	require.NoError(t, err)

	// Returned to teacher = unclaimed 1,000,000 + student's unused 700,000.
	assert.Equal(t, 1_700_000, refunded)

	// Student's unused grant is reclaimed to zero.
	var student model.User
	require.NoError(t, model.DB.First(&student, env.studentB.Id).Error)
	assert.Equal(t, 0, student.Quota)

	// Teacher: 3,000,000 + 1,700,000 = 4,700,000.
	require.NoError(t, model.DB.First(&teacher, env.teacherA.Id).Error)
	assert.Equal(t, 4_700_000, teacher.Quota)

	// Reclaim OFF: a second pool keeps students' claimed points on close.
	keepPool := &model.PointPool{
		CreatorId:    env.teacherA.Id,
		CreatorRole:  env.teacherA.Role,
		CreatorName:  env.teacherA.Username,
		Name:         "Keep Pool",
		TotalBudget:  1_000_000,
		PerUserQuota: 1_000_000,
		// ReclaimClaimedOnClose defaults to 0 (off)
	}
	require.NoError(t, model.CreatePointPool(keepPool))
	_, _, err = model.ClaimPointPoolByCode(keepPool.ClaimCode, env.studentA.Id, env.studentA.Username, time.Now())
	require.NoError(t, err)
	var keepStudent model.User
	require.NoError(t, model.DB.First(&keepStudent, env.studentA.Id).Error)
	keepBefore := keepStudent.Quota
	_, keepRefunded, err := model.UpdatePointPoolStatus(keepPool.Id, env.teacherA.Id, env.teacherA.Role, model.PointPoolStatusClosed)
	require.NoError(t, err)
	assert.Equal(t, 0, keepRefunded) // fully claimed, nothing unclaimed; reclaim off -> 0
	require.NoError(t, model.DB.First(&keepStudent, env.studentA.Id).Error)
	assert.Equal(t, keepBefore, keepStudent.Quota) // student keeps claimed points
}

func TestPointPoolDateTimeRangeClaimWindow(t *testing.T) {
	env := setupPointPoolTestEnv(t)

	startAt := time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local).Unix()
	endAt := time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local).Unix()

	// Invalid range: end <= start rejected.
	_, badResp := callPoolHandler(t, CreatePointPool, http.MethodPost, "/api/pool/", createPointPoolRequest{
		Name:            "Invalid Window Pool",
		TotalBudget:     1_000_000,
		PerUserQuota:    500_000,
		ScheduleEnabled: true,
		ScheduleStartAt: endAt,
		ScheduleEndAt:   startAt,
	}, env.teacherA, nil)
	assert.False(t, badResp["success"].(bool))

	// Invalid range: start >= expires_at rejected.
	_, badExpResp := callPoolHandler(t, CreatePointPool, http.MethodPost, "/api/pool/", createPointPoolRequest{
		Name:            "Start After Expiry Pool",
		TotalBudget:     1_000_000,
		PerUserQuota:    500_000,
		ScheduleEnabled: true,
		ScheduleStartAt: startAt,
		ScheduleEndAt:   endAt,
		ExpiresAt:       startAt - 60,
	}, env.teacherA, nil)
	assert.False(t, badExpResp["success"].(bool))

	// Valid absolute date-time range pool.
	_, resp := callPoolHandler(t, CreatePointPool, http.MethodPost, "/api/pool/", createPointPoolRequest{
		Name:            "Dec 15 Workshop",
		TotalBudget:     2_000_000,
		PerUserQuota:    1_000_000,
		ScheduleEnabled: true,
		ScheduleStartAt: startAt,
		ScheduleEndAt:   endAt,
	}, env.admin, nil)
	require.True(t, resp["success"].(bool), "%v", resp)
	data := resp["data"].(map[string]any)
	poolID := int(data["id"].(float64))
	claimCode := data["claim_code"].(string)

	pool, err := model.GetPointPoolByID(poolID)
	require.NoError(t, err)
	assert.Equal(t, startAt, pool.ScheduleStartAt)
	assert.Equal(t, endAt, pool.ScheduleEndAt)
	assert.Empty(t, pool.ScheduleDays)
	assert.Empty(t, pool.ScheduleStart)
	assert.Empty(t, pool.ScheduleEnd)

	// Before start -> outside window.
	before := time.Unix(startAt-60, 0)
	assert.False(t, pool.IsClaimWindowOpen(before))
	_, _, err = model.ClaimPointPoolByCode(claimCode, env.studentA.Id, env.studentA.Username, before)
	assert.ErrorIs(t, err, model.ErrPointPoolOutsideSchedule)

	// After end -> outside window.
	after := time.Unix(endAt+60, 0)
	assert.False(t, pool.IsClaimWindowOpen(after))
	_, _, err = model.ClaimPointPoolByCode(claimCode, env.studentA.Id, env.studentA.Username, after)
	assert.ErrorIs(t, err, model.ErrPointPoolOutsideSchedule)

	// Inside window -> claim succeeds.
	inside := time.Unix(startAt+1800, 0)
	assert.True(t, pool.IsClaimWindowOpen(inside))
	_, granted, err := model.ClaimPointPoolByCode(claimCode, env.studentA.Id, env.studentA.Username, inside)
	require.NoError(t, err)
	assert.Equal(t, 1_000_000, granted)

	// Preview includes schedule_start_at and schedule_end_at.
	_, previewResp := callPoolHandler(t, PreviewPointPoolClaim, http.MethodGet, "/api/pool/claim/"+claimCode, nil, env.studentB, gin.Params{{Key: "code", Value: claimCode}})
	require.True(t, previewResp["success"].(bool), "%v", previewResp)
	preview := previewResp["data"].(map[string]any)
	assert.Equal(t, float64(startAt), preview["schedule_start_at"])
	assert.Equal(t, float64(endAt), preview["schedule_end_at"])
}
