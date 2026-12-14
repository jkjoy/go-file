package controller

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"go-file/common"
	"go-file/model"
	"net/http"
	"runtime"
	"strconv"
	"time"
)

func GetIndexPage(c *gin.Context) {
	query := c.Query("query")
	isQuery := query != ""
	p, _ := strconv.Atoi(c.Query("p"))
	if p < 0 {
		p = 0
	}
	next := p + 1
	prev := common.IntMax(0, p-1)

	startIdx := p * common.ItemsPerPage

	files, err := model.QueryFiles(query, startIdx)
	if err != nil {
		common.RenderPage(c, http.StatusOK, "error.html", gin.H{
			"message":  err.Error(),
			"option":   common.OptionMap,
			"username": c.GetString("username"),
		})
		return
	}
	if len(files) < common.ItemsPerPage {
		next = 0
	}

	common.RenderPage(c, http.StatusOK, "index.html", gin.H{
		"message":  "",
		"option":   common.OptionMap,
		"username": c.GetString("username"),
		"files":    files,
		"isQuery":  isQuery,
		"page":     p,
		"next":     next,
		"prev":     prev,
	})
}

func GetManagePage(c *gin.Context) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	var uptime = time.Since(common.StartTime)
	role := c.GetInt("role")
	userId := c.GetInt("id")
	now := time.Now()
	stats := model.GetMemberStats(now)

	var currentUserDTO UserDTO
	if user, err := model.GetUserById(userId); err == nil && user != nil {
		_ = user.EnsureInviteCode()
		currentUserDTO = toUserDTO(user, now)
	}

	common.RenderPage(c, http.StatusOK, "manage.html", gin.H{
		"message":                 "",
		"option":                  common.OptionMap,
		"username":                c.GetString("username"),
		"memory":                  fmt.Sprintf("%d MB", m.Sys/1024/1024),
		"uptime":                  common.Seconds2Time(int(uptime.Seconds())),
		"userNum":                 model.CountTable("users"),
		"activeVipNum":            stats.ActiveVip,
		"invitedNum":              stats.Invited,
		"fileNum":                 model.CountTable("files"),
		"imageNum":                model.CountTable("images"),
		"FileUploadPermission":    common.FileUploadPermission,
		"FileDownloadPermission":  common.FileDownloadPermission,
		"ImageUploadPermission":   common.ImageUploadPermission,
		"ImageDownloadPermission": common.ImageDownloadPermission,
		"RegisterMode":            common.RegisterMode,
		"AllowUserInvite":         common.AllowUserInvite,
		"isAdmin":                 role == common.RoleAdminUser,
		"currentUser":             currentUserDTO,
		"StatEnabled":             common.StatEnabled,
		"StatRetentionDays":       common.StatRetentionDays,
	})
}

func GetImagePage(c *gin.Context) {
	common.RenderPage(c, http.StatusOK, "image.html", gin.H{
		"message":  "",
		"option":   common.OptionMap,
		"username": c.GetString("username"),
	})
}

func GetLoginPage(c *gin.Context) {
	common.RenderPage(c, http.StatusOK, "login.html", gin.H{
		"message":      "",
		"option":       common.OptionMap,
		"username":     c.GetString("username"),
		"registerMode": common.RegisterMode,
	})
}

func GetRegisterPage(c *gin.Context) {
	inviteCode := common.NormalizeInviteCode(c.Query("code"))
	if inviteCode == "" {
		inviteCode = common.NormalizeInviteCode(c.Query("invite"))
	}
	var check *model.InviteCheckResult
	if inviteCode != "" {
		res := model.CheckInviteCode(inviteCode, time.Now())
		check = &res
	}
	common.RenderPage(c, http.StatusOK, "register.html", gin.H{
		"message":         "",
		"option":          common.OptionMap,
		"username":        c.GetString("username"),
		"inviteCode":      inviteCode,
		"inviteCheck":     check,
		"registerMode":    common.RegisterMode,
		"allowUserInvite": common.AllowUserInvite,
	})
}

func GetHelpPage(c *gin.Context) {
	common.RenderPage(c, http.StatusOK, "help.html", gin.H{
		"message":  "",
		"option":   common.OptionMap,
		"username": c.GetString("username"),
	})
}

func Get404Page(c *gin.Context) {
	common.RenderPage(c, http.StatusNotFound, "404.html", gin.H{
		"message":  "",
		"option":   common.OptionMap,
		"username": c.GetString("username"),
	})
}
