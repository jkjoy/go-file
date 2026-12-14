package controller

import (
	"encoding/json"
	"go-file/common"
	"go-file/model"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type UserDTO struct {
	Id             int    `json:"id"`
	Username       string `json:"username"`
	DisplayName    string `json:"displayName"`
	Role           int    `json:"role"`
	EffectiveRole  int    `json:"effectiveRole"`
	IsVipActive    bool   `json:"isVipActive"`
	IsVipExpired   bool   `json:"isVipExpired"`
	Status         int    `json:"status"`
	VipExpireAt    int64  `json:"vipExpireAt"`
	InviteCode     string `json:"inviteCode"`
	InvitedBy      int    `json:"invitedBy"`
	InvitedByName  string `json:"invitedByName"`
	UsedInviteCode string `json:"usedInviteCode"`
	InviteCount    int    `json:"inviteCount"`
	CreatedAt      int64  `json:"createdAt"`
	LastLoginAt    int64  `json:"lastLoginAt"`
	Remark         string `json:"remark"`
}

func toUserDTO(u *model.User, now time.Time) UserDTO {
	return UserDTO{
		Id:             u.Id,
		Username:       u.Username,
		DisplayName:    u.DisplayName,
		Role:           u.Role,
		EffectiveRole:  u.EffectiveRole(now),
		IsVipActive:    u.IsVipActive(now),
		IsVipExpired:   u.IsVipExpired(now),
		Status:         u.Status,
		VipExpireAt:    u.VipExpireAt,
		InviteCode:     u.InviteCode,
		InvitedBy:      u.InvitedBy,
		InvitedByName:  u.InvitedByName,
		UsedInviteCode: u.UsedInviteCode,
		InviteCount:    u.InviteCount,
		CreatedAt:      u.CreatedAt,
		LastLoginAt:    u.LastLoginAt,
		Remark:         u.Remark,
	}
}

func saveUserSession(c *gin.Context, user *model.User) error {
	session := sessions.Default(c)
	session.Set("id", user.Id)
	session.Set("username", user.Username)
	session.Set("role", user.EffectiveRole(time.Now()))
	return session.Save()
}

func Login(c *gin.Context) {
	username := strings.TrimSpace(c.PostForm("username"))
	password := c.PostForm("password")
	user, err := model.AuthenticateUser(username, password)
	if err != nil || user == nil {
		msg := "用户名或密码错误，或者该用户已被封禁"
		if err != nil && err.Error() == "该账号已被封禁" {
			msg = "该账号已被封禁，请联系管理员"
		}
		common.RenderPage(c, http.StatusForbidden, "login.html", gin.H{
			"message":  msg,
			"option":   common.OptionMap,
			"username": c.GetString("username"),
		})
		return
	}

	if err := saveUserSession(c, user); err != nil {
		common.RenderPage(c, http.StatusForbidden, "login.html", gin.H{
			"message":  "无法保存会话信息，请重试",
			"option":   common.OptionMap,
			"username": c.GetString("username"),
		})
		return
	}
	redirectUrl := c.Request.Referer()
	if redirectUrl == "" || strings.HasSuffix(redirectUrl, "/login") || strings.Contains(redirectUrl, "/register") {
		redirectUrl = "/"
	}
	c.Redirect(http.StatusFound, redirectUrl)
}

func Logout(c *gin.Context) {
	session := sessions.Default(c)
	session.Options(sessions.Options{MaxAge: -1})
	_ = session.Save()
	c.Redirect(http.StatusFound, "/login")
}

type RegisterRequest struct {
	Username        string `json:"username"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirmPassword"`
	DisplayName     string `json:"displayName"`
	InviteCode      string `json:"inviteCode"`
}

func Register(c *gin.Context) {
	username := strings.TrimSpace(c.PostForm("username"))
	password := c.PostForm("password")
	confirmPassword := c.PostForm("confirmPassword")
	displayName := strings.TrimSpace(c.PostForm("displayName"))
	inviteCode := common.NormalizeInviteCode(c.PostForm("inviteCode"))

	renderErr := func(msg string) {
		var check *model.InviteCheckResult
		if inviteCode != "" {
			res := model.CheckInviteCode(inviteCode, time.Now())
			check = &res
		}
		common.RenderPage(c, http.StatusBadRequest, "register.html", gin.H{
			"message":         msg,
			"option":          common.OptionMap,
			"username":        c.GetString("username"),
			"formUsername":    username,
			"formDisplayName": displayName,
			"inviteCode":      inviteCode,
			"inviteCheck":     check,
			"registerMode":    common.RegisterMode,
			"allowUserInvite": common.AllowUserInvite,
		})
	}

	if confirmPassword != "" && password != confirmPassword {
		renderErr("两次输入的密码不一致")
		return
	}

	user, err := model.RegisterUserWithInvite(model.RegisterParams{
		Username:    username,
		Password:    password,
		DisplayName: displayName,
		InviteCode:  inviteCode,
	}, time.Now())
	if err != nil {
		renderErr(err.Error())
		return
	}

	if err := saveUserSession(c, user); err != nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	c.Redirect(http.StatusFound, "/")
}

func RegisterAPI(c *gin.Context) {
	var req RegisterRequest
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的请求参数",
		})
		return
	}
	if req.ConfirmPassword != "" && req.Password != req.ConfirmPassword {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "两次输入的密码不一致",
		})
		return
	}

	now := time.Now()
	user, err := model.RegisterUserWithInvite(model.RegisterParams{
		Username:    req.Username,
		Password:    req.Password,
		DisplayName: req.DisplayName,
		InviteCode:  req.InviteCode,
	}, now)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	_ = saveUserSession(c, user)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "注册成功",
		"data":    toUserDTO(user, now),
	})
}

func GetSelfProfile(c *gin.Context) {
	userId := c.GetInt("id")
	user, err := model.GetUserById(userId)
	if err != nil || user == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "用户不存在",
		})
		return
	}
	_ = user.EnsureInviteCode()
	records, totalInvited, _ := model.ListInviteRecords("", user.Id, 1, 20)
	now := time.Now()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"user":            toUserDTO(user, now),
			"allowUserInvite": common.AllowUserInvite,
			"registerMode":    common.RegisterMode,
			"invitedRecords":  records,
			"invitedTotal":    totalInvited,
		},
	})
}

func ResetSelfInviteCode(c *gin.Context) {
	userId := c.GetInt("id")
	user, err := model.GetUserById(userId)
	if err != nil || user == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "用户不存在",
		})
		return
	}
	code, err := user.ResetInviteCode()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "个人邀请码已重置",
		"data":    code,
	})
}

type UpdateSelfRequest struct {
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

func UpdateSelf(c *gin.Context) {
	var req UpdateSelfRequest
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	userId := c.GetInt("id")
	user, err := model.GetUserById(userId)
	if err != nil || user == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "用户不存在",
		})
		return
	}

	updates := map[string]interface{}{}
	if displayName := strings.TrimSpace(req.DisplayName); displayName != "" {
		if len([]rune(displayName)) > 32 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "显示名称不能超过 32 个字符",
			})
			return
		}
		updates["display_name"] = displayName
	}
	if req.Password != "" {
		if len(req.Password) < 6 || len(req.Password) > 72 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "密码长度需在 6 到 72 位之间",
			})
			return
		}
		hashed, err := common.HashPassword(req.Password)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		updates["password"] = hashed
	}
	if len(updates) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "没有需要更新的内容",
		})
		return
	}

	if err := user.UpdateFields(updates); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

type CreateUserRequest struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
	Role        int    `json:"role"`
	Type        string `json:"type"` // backward-compatible string role field
	VipDays     int    `json:"vipDays"`
	VipExpireAt int64  `json:"vipExpireAt"`
	Remark      string `json:"remark"`
}

func isValidUserRole(role int) bool {
	return role == common.RoleCommonUser || role == common.RoleVipUser || role == common.RoleAdminUser
}

// CreateUser allows administrators to create a member directly.
func CreateUser(c *gin.Context) {
	var req CreateUserRequest
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	username := strings.TrimSpace(req.Username)
	if err := common.ValidateUsername(username); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	if len(req.Password) < 6 || len(req.Password) > 72 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "初始密码长度需在 6 到 72 位之间",
		})
		return
	}

	role := req.Role
	if role == 0 && req.Type != "" {
		if parsed, err := strconv.Atoi(req.Type); err == nil {
			role = parsed
		}
	}
	if role == 0 {
		role = common.RoleCommonUser
	}
	if !isValidUserRole(role) {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无效的用户角色",
		})
		return
	}

	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = username
	}
	now := time.Now()
	var vipExpireAt int64
	if role == common.RoleVipUser {
		if req.VipExpireAt > 0 {
			vipExpireAt = req.VipExpireAt
		} else if req.VipDays > 0 {
			vipExpireAt = now.AddDate(0, 0, req.VipDays).Unix()
		}
	}

	user := model.User{
		Username:    username,
		Password:    req.Password,
		DisplayName: displayName,
		Role:        role,
		Status:      common.UserStatusEnabled,
		VipExpireAt: vipExpireAt,
		Remark:      strings.TrimSpace(req.Remark),
		CreatedAt:   now.Unix(),
	}

	if err := user.Insert(); err != nil {
		msg := err.Error()
		if strings.Contains(strings.ToLower(msg), "unique") || strings.Contains(strings.ToLower(msg), "duplicate") {
			msg = "该用户名已存在"
		}
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": msg,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    toUserDTO(&user, now),
	})
}

func ListMembers(c *gin.Context) {
	keyword := c.Query("keyword")
	roleFilter := c.Query("role")
	statusFilter, _ := strconv.Atoi(c.Query("status"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "15"))

	now := time.Now()
	users, total, err := model.ListMembers(keyword, roleFilter, statusFilter, page, pageSize, now)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	items := make([]UserDTO, 0, len(users))
	for _, u := range users {
		items = append(items, toUserDTO(u, now))
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"items":    items,
			"total":    total,
			"page":     page,
			"pageSize": pageSize,
			"stats":    model.GetMemberStats(now),
		},
	})
}

type UpdateMemberRequest struct {
	DisplayName *string `json:"displayName"`
	Role        *int    `json:"role"`
	Status      *int    `json:"status"`
	VipMode     string  `json:"vipMode"` // "keep" | "permanent" | "days" | "extend_days" | "timestamp"
	VipDays     int     `json:"vipDays"`
	VipExpireAt int64   `json:"vipExpireAt"`
	Password    string  `json:"password"`
	Remark      *string `json:"remark"`
}

func UpdateMember(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的会员 ID",
		})
		return
	}
	var req UpdateMemberRequest
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	user, err := model.GetUserById(id)
	if err != nil || user == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "会员不存在",
		})
		return
	}

	currentAdminId := c.GetInt("id")
	updates := map[string]interface{}{}
	now := time.Now()

	nextRole := user.Role
	if req.Role != nil {
		if !isValidUserRole(*req.Role) {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无效的用户角色",
			})
			return
		}
		if user.Id == currentAdminId && *req.Role != common.RoleAdminUser {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "不能降级当前登录的管理员账号",
			})
			return
		}
		if user.Role == common.RoleAdminUser && *req.Role != common.RoleAdminUser && model.CountEnabledAdmins(user.Id) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "系统至少需要保留一位可用的管理员",
			})
			return
		}
		nextRole = *req.Role
		updates["role"] = nextRole
		if nextRole != common.RoleVipUser {
			updates["vip_expire_at"] = int64(0)
		}
	}

	if req.Status != nil {
		if *req.Status != common.UserStatusEnabled && *req.Status != common.UserStatusDisabled {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无效的账号状态",
			})
			return
		}
		if user.Id == currentAdminId && *req.Status == common.UserStatusDisabled {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "不能封禁当前登录的管理员账号",
			})
			return
		}
		if user.Role == common.RoleAdminUser && *req.Status == common.UserStatusDisabled && model.CountEnabledAdmins(user.Id) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "系统至少需要保留一位可用的管理员",
			})
			return
		}
		updates["status"] = *req.Status
	}

	if nextRole == common.RoleVipUser {
		switch req.VipMode {
		case "permanent":
			updates["vip_expire_at"] = int64(0)
		case "days":
			if req.VipDays <= 0 {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": "VIP 天数必须大于 0",
				})
				return
			}
			updates["vip_expire_at"] = now.AddDate(0, 0, req.VipDays).Unix()
		case "extend_days":
			if req.VipDays <= 0 {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": "续期天数必须大于 0",
				})
				return
			}
			base := now
			if user.Role == common.RoleVipUser && user.VipExpireAt > now.Unix() {
				base = time.Unix(user.VipExpireAt, 0)
			}
			updates["vip_expire_at"] = base.AddDate(0, 0, req.VipDays).Unix()
		case "timestamp":
			if req.VipExpireAt < 0 {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": "无效的到期时间",
				})
				return
			}
			updates["vip_expire_at"] = req.VipExpireAt
		}
	}

	if req.DisplayName != nil {
		dn := strings.TrimSpace(*req.DisplayName)
		if dn == "" {
			dn = user.Username
		}
		if len([]rune(dn)) > 32 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "显示名称不能超过 32 个字符",
			})
			return
		}
		updates["display_name"] = dn
	}

	if req.Remark != nil {
		updates["remark"] = strings.TrimSpace(*req.Remark)
	}

	if req.Password != "" {
		if len(req.Password) < 6 || len(req.Password) > 72 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "密码长度需在 6 到 72 位之间",
			})
			return
		}
		hashed, err := common.HashPassword(req.Password)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		updates["password"] = hashed
	}

	if len(updates) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "",
			"data":    toUserDTO(user, now),
		})
		return
	}

	if err := user.UpdateFields(updates); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	updated, _ := model.GetUserById(id)
	if updated == nil {
		updated = user
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "会员信息已更新",
		"data":    toUserDTO(updated, now),
	})
}

func DeleteMember(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的会员 ID",
		})
		return
	}
	user, err := model.GetUserById(id)
	if err != nil || user == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "会员不存在",
		})
		return
	}
	if user.Id == c.GetInt("id") {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "不能删除当前登录的管理员账号",
		})
		return
	}
	if user.Role == common.RoleAdminUser && model.CountEnabledAdmins(user.Id) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "系统至少需要保留一位可用的管理员",
		})
		return
	}
	if err := user.Delete(); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "会员已删除",
	})
}

type ManageRequest struct {
	Username string `json:"username"`
	Action   string `json:"action"`
	VipDays  int    `json:"vipDays"`
}

// ManageUser keeps compatibility with legacy quick-action requests.
func ManageUser(c *gin.Context) {
	var req ManageRequest
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	user, err := model.GetUserByUsername(req.Username)
	if err != nil || user == nil || user.Id == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "用户不存在",
		})
		return
	}

	currentAdminId := c.GetInt("id")
	updates := map[string]interface{}{}
	switch req.Action {
	case "disable":
		if user.Id == currentAdminId {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "不能封禁当前登录账号"})
			return
		}
		if user.Role == common.RoleAdminUser && model.CountEnabledAdmins(user.Id) == 0 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "系统至少需要保留一位可用管理员"})
			return
		}
		updates["status"] = common.UserStatusDisabled
	case "enable":
		updates["status"] = common.UserStatusEnabled
	case "delete":
		if user.Id == currentAdminId {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "不能删除当前登录账号"})
			return
		}
		if user.Role == common.RoleAdminUser && model.CountEnabledAdmins(user.Id) == 0 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "系统至少需要保留一位可用管理员"})
			return
		}
		if err := user.Delete(); err != nil {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
		return
	case "promote":
		updates["role"] = common.RoleAdminUser
		updates["vip_expire_at"] = int64(0)
	case "demote":
		if user.Id == currentAdminId {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "不能降级当前登录账号"})
			return
		}
		if user.Role == common.RoleAdminUser && model.CountEnabledAdmins(user.Id) == 0 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "系统至少需要保留一位可用管理员"})
			return
		}
		updates["role"] = common.RoleCommonUser
		updates["vip_expire_at"] = int64(0)
	case "set_vip":
		updates["role"] = common.RoleVipUser
		if req.VipDays > 0 {
			updates["vip_expire_at"] = time.Now().AddDate(0, 0, req.VipDays).Unix()
		} else {
			updates["vip_expire_at"] = int64(0)
		}
	case "cancel_vip":
		updates["role"] = common.RoleCommonUser
		updates["vip_expire_at"] = int64(0)
	default:
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "未知的操作类型"})
		return
	}

	if err := user.UpdateFields(updates); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func GenerateNewUserToken(c *gin.Context) {
	userId := c.GetInt("id")
	user, err := model.GetUserById(userId)
	if err != nil || user == nil || user.Id == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "用户不存在",
		})
		return
	}
	newToken := strings.Replace(uuid.New().String(), "-", "", -1)
	if err := user.UpdateFields(map[string]interface{}{"token": newToken}); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    newToken,
	})
}
