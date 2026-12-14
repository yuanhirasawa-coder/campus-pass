package controller

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCourseGroupClaimBoundary(t *testing.T) {
	env := setupPointPoolTestEnv(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CourseGroup{}, &model.CourseGroupMember{}))

	course, err := model.CreateCourseGroup(env.teacherA.Id, env.teacherA.Username, "AI Workshop Spring")
	require.NoError(t, err)
	require.NotEmpty(t, course.JoinCode)

	// Pool bound to the course.
	bound := &model.PointPool{
		CreatorId: env.teacherA.Id, CreatorRole: env.teacherA.Role, CreatorName: env.teacherA.Username,
		Name: "Bound Pool", TotalBudget: 2_000_000, PerUserQuota: 500_000, CourseGroupId: course.Id,
	}
	require.NoError(t, model.CreatePointPool(bound))

	// Non-member (studentB) cannot claim the bound pool.
	_, _, err = model.ClaimPointPoolByCode(bound.ClaimCode, env.studentB.Id, env.studentB.Username, time.Now())
	assert.ErrorIs(t, err, model.ErrPointPoolNotMember)

	// Student joins, then claim succeeds.
	_, already, err := model.JoinCourseGroupByCode(course.JoinCode, env.studentA.Id, env.studentA.Username)
	require.NoError(t, err)
	assert.False(t, already)
	_, granted, err := model.ClaimPointPoolByCode(bound.ClaimCode, env.studentA.Id, env.studentA.Username, time.Now())
	require.NoError(t, err)
	assert.Equal(t, 500_000, granted)

	// Joining again is a no-op.
	_, already, err = model.JoinCourseGroupByCode(course.JoinCode, env.studentA.Id, env.studentA.Username)
	require.NoError(t, err)
	assert.True(t, already)

	// Member's joined-courses view lists the bound pool.
	courses, err := model.ListJoinedCoursesWithPools(env.studentA.Id, time.Now())
	require.NoError(t, err)
	require.Len(t, courses, 1)
	assert.Equal(t, "AI Workshop Spring", courses[0].Name)
	require.Len(t, courses[0].Pools, 1)
	assert.Equal(t, "Bound Pool", courses[0].Pools[0].Name)
	assert.True(t, courses[0].Pools[0].AlreadyClaimed)

	// A non-member sees no courses.
	none, err := model.ListJoinedCoursesWithPools(env.studentB.Id, time.Now())
	require.NoError(t, err)
	assert.Empty(t, none)

	// Unbound pool (CourseGroupId=0) stays open to anyone.
	unbound := &model.PointPool{
		CreatorId: env.teacherA.Id, CreatorRole: env.teacherA.Role, CreatorName: env.teacherA.Username,
		Name: "Open Pool", TotalBudget: 1_000_000, PerUserQuota: 500_000,
	}
	require.NoError(t, model.CreatePointPool(unbound))
	_, _, err = model.ClaimPointPoolByCode(unbound.ClaimCode, env.studentB.Id, env.studentB.Username, time.Now())
	require.NoError(t, err)

	// Wrong code fails clearly.
	_, _, err = model.JoinCourseGroupByCode("class-nope99", env.studentB.Id, env.studentB.Username)
	assert.ErrorIs(t, err, model.ErrCourseGroupNotFound)
}
