package middleware

import (
	"go-file/common"
	"go-file/model"
	"net/http"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

type resolvedAuth struct {
	id            int
	username      string
	role          int
	effectiveRole int
	authenticated bool
	byToken       bool
}

func resolveRequestUser(c *gin.Context, allowToken bool) resolvedAuth {
	session := sessions.Default(c)
	sessionUsername := session.Get("username")
	sessionRole := session.Get("role")
	sessionId := session.Get("id")

	if sessionUsername != nil {
		usernameStr, _ := sessionUsername.(string)
		roleInt, _ := sessionRole.(int)
		idInt, _ := sessionId.(int)

		if model.DB != nil && idInt > 0 {
			user, err := model.GetUserById(idInt)
			if err != nil || user == nil || user.Status != common.UserStatusEnabled {
				session.Clear()
				_ = session.Save()
				return resolvedAuth{}
			}
			eff := user.EffectiveRole(time.Now())
			return resolvedAuth{
				id:            user.Id,
				username:      user.Username,
				role:          user.Role,
				effectiveRole: eff,
				authenticated: true,
			}
		}
		if usernameStr != "" {
			return resolvedAuth{
				id:            idInt,
				username:      usernameStr,
				role:          roleInt,
				effectiveRole: roleInt,
				authenticated: true,
			}
		}
	}

	if allowToken {
		token := c.Request.Header.Get("Authorization")
		user := model.ValidateUserToken(token)
		if user != nil && user.Username != "" {
			eff := user.EffectiveRole(time.Now())
			return resolvedAuth{
				id:            user.Id,
				username:      user.Username,
				role:          user.Role,
				effectiveRole: eff,
				authenticated: true,
				byToken:       true,
			}
		}
	}
	return resolvedAuth{}
}

func WebAuth() func(c *gin.Context) {
	return func(c *gin.Context) {
		auth := resolveRequestUser(c, false)
		if !auth.authenticated {
			common.RenderPage(c, http.StatusForbidden, "login.html", gin.H{
				"message": "未登录或登录已过期",
				"option":  common.OptionMap,
			})
			c.Abort()
			return
		}
		c.Set("username", auth.username)
		c.Set("role", auth.effectiveRole)
		c.Set("rawRole", auth.role)
		c.Set("id", auth.id)
		c.Next()
	}
}

func ExtractUserInfo() func(c *gin.Context) {
	return func(c *gin.Context) {
		auth := resolveRequestUser(c, false)
		if auth.authenticated {
			c.Set("username", auth.username)
			c.Set("role", auth.effectiveRole)
			c.Set("rawRole", auth.role)
			c.Set("id", auth.id)
		} else {
			c.Set("username", "")
			c.Set("role", common.RoleGuestUser)
		}
		c.Next()
	}
}

func ApiAuth() func(c *gin.Context) {
	return func(c *gin.Context) {
		auth := resolveRequestUser(c, true)
		if !auth.authenticated {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "无权进行此操作，未登录或 token 无效",
			})
			c.Abort()
			return
		}
		c.Set("username", auth.username)
		c.Set("role", auth.effectiveRole)
		c.Set("rawRole", auth.role)
		c.Set("id", auth.id)
		if auth.byToken {
			c.Set("authByToken", "true")
		}
		c.Next()
	}
}

func ApiAdminAuth() func(c *gin.Context) {
	return func(c *gin.Context) {
		auth := resolveRequestUser(c, true)
		if !auth.authenticated || auth.effectiveRole != common.RoleAdminUser {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "无权进行此操作，未登录或 token 无效，或没有权限",
			})
			c.Abort()
			return
		}
		c.Set("username", auth.username)
		c.Set("role", auth.effectiveRole)
		c.Set("rawRole", auth.role)
		c.Set("id", auth.id)
		if auth.byToken {
			c.Set("authByToken", "true")
		}
		c.Next()
	}
}

func NoTokenAuth() func(c *gin.Context) {
	return func(c *gin.Context) {
		authByToken := c.GetString("authByToken")
		if authByToken == "true" {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "该接口不能使用 token 进行验证",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
