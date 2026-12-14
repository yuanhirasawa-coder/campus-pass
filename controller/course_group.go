package controller

import (
	"errors"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type createCourseGroupRequest struct {
	Name string `json:"name"`
}

type joinCourseGroupRequest struct {
	Code string `json:"code"`
}

func courseGroupErrorMessage(err error) string {
	switch {
	case errors.Is(err, model.ErrCourseGroupNotFound):
		return "Course not found, please check the join code"
	case errors.Is(err, model.ErrCourseGroupInvalid):
		return "Invalid course parameters"
	case errors.Is(err, model.ErrCourseGroupForbidden):
		return "You do not have permission to use this course"
	case errors.Is(err, model.ErrPointPoolNotMember):
		return "This point pool is limited to course members"
	default:
		return err.Error()
	}
}

// CreateCourseGroup (teacher/admin): create a course and get a join code.
func CreateCourseGroup(c *gin.Context) {
	var req createCourseGroupRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	group, err := model.CreateCourseGroup(c.GetInt("id"), c.GetString("username"), req.Name)
	if err != nil {
		common.ApiErrorT(c, courseGroupErrorMessage(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": group})
}

// ListCourseGroups (teacher/admin): list my courses (admins see all).
func ListCourseGroups(c *gin.Context) {
	includeAll := c.GetInt("role") >= common.RoleAdminUser && c.Query("all") == "1"
	groups, err := model.ListCourseGroupsByTeacher(c.GetInt("id"), includeAll)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": groups})
}

// JoinCourseGroup (any logged-in user): join a course by its code.
func JoinCourseGroup(c *gin.Context) {
	var req joinCourseGroupRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	group, already, err := model.JoinCourseGroupByCode(req.Code, c.GetInt("id"), c.GetString("username"))
	if err != nil {
		common.ApiErrorT(c, courseGroupErrorMessage(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{
		"id":           group.Id,
		"name":         group.Name,
		"teacher_name": group.TeacherName,
		"already":      already,
	}})
}

// ListMyCourses (any logged-in user): joined courses with their open pools.
func ListMyCourses(c *gin.Context) {
	courses, err := model.ListJoinedCoursesWithPools(c.GetInt("id"), time.Now())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": courses})
}
