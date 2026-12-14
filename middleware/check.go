package middleware

import (
	"go-file/common"
	"net/http"

	"github.com/gin-gonic/gin"
)

func permissionCheckHelper(c *gin.Context, requiredPermission int) {
	c.Set("role", common.RoleGuestUser)
	auth := resolveRequestUser(c, true)
	username := ""
	role := common.RoleGuestUser
	if auth.authenticated {
		username = auth.username
		role = auth.effectiveRole
		c.Set("username", username)
		c.Set("id", auth.id)
		if auth.byToken {
			c.Set("authByToken", "true")
		}
	} else {
		c.Set("username", "访客用户")
	}

	if requiredPermission == common.RoleGuestUser {
		c.Set("role", role)
		c.Next()
		return
	}
	if !auth.authenticated || role < requiredPermission {
		message := "无权进行此操作，请检查你是否登录或者是否有相关权限"
		if requiredPermission == common.RoleVipUser {
			message = "此操作仅限 VIP 会员及以上权限使用，请升级会员或联系管理员"
		}
		if c.Request.URL.Path == "/explorer" {
			common.RenderPage(c, http.StatusForbidden, "error.html", gin.H{
				"message":  message,
				"option":   common.OptionMap,
				"username": username,
			})
		} else {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": message,
			})
		}
		c.Abort()
		return
	}
	c.Set("role", role)
	c.Next()
}

func ImageDownloadPermissionCheck() func(c *gin.Context) {
	return func(c *gin.Context) {
		permissionCheckHelper(c, common.ImageDownloadPermission)
	}
}

func ImageUploadPermissionCheck() func(c *gin.Context) {
	return func(c *gin.Context) {
		permissionCheckHelper(c, common.ImageUploadPermission)
	}
}

func FileDownloadPermissionCheck() func(c *gin.Context) {
	return func(c *gin.Context) {
		permissionCheckHelper(c, common.FileDownloadPermission)
	}
}

func FileUploadPermissionCheck() func(c *gin.Context) {
	return func(c *gin.Context) {
		permissionCheckHelper(c, common.FileUploadPermission)
	}
}
