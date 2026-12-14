package router

import (
	"go-file/controller"
	"go-file/middleware"

	"github.com/gin-gonic/gin"
)

func setApiRouter(router *gin.Engine) {
	router.Use(middleware.GlobalAPIRateLimit())
	router.GET("/status", controller.GetStatus)
	router.POST("/api/file", middleware.FileUploadPermissionCheck(), controller.UploadFile)
	router.POST("/api/image", middleware.ImageUploadPermissionCheck(), controller.UploadImage)
	router.GET("/api/notice", controller.GetNotice)
	router.GET("/api/invite/check", controller.CheckInviteCode)
	router.POST("/api/register", middleware.CriticalRateLimit(), controller.RegisterAPI)

	basicAuth := router.Group("/api")
	basicAuth.Use(middleware.ApiAuth())
	{
		basicAuth.DELETE("/file", controller.DeleteFile)
		basicAuth.DELETE("/image", controller.DeleteImage)
		basicAuth.GET("/user/self", controller.GetSelfProfile)
		basicAuth.PUT("/user", middleware.NoTokenAuth(), controller.UpdateSelf)
		basicAuth.POST("/user/invite_code/reset", middleware.NoTokenAuth(), controller.ResetSelfInviteCode)
		basicAuth.POST("/token", controller.GenerateNewUserToken)
	}

	adminAuth := router.Group("/api")
	adminAuth.Use(middleware.ApiAdminAuth())
	{
		adminAuth.POST("/user", controller.CreateUser)
		adminAuth.PUT("/manage_user", controller.ManageUser)

		adminAuth.GET("/members", controller.ListMembers)
		adminAuth.PUT("/members/:id", controller.UpdateMember)
		adminAuth.DELETE("/members/:id", controller.DeleteMember)

		adminAuth.GET("/invites", controller.ListInviteCodes)
		adminAuth.POST("/invites", controller.CreateInviteCodes)
		adminAuth.PUT("/invites/:id", controller.UpdateInviteCode)
		adminAuth.DELETE("/invites/:id", controller.DeleteInviteCode)
		adminAuth.GET("/invites/records", controller.ListInviteRecords)

		adminAuth.GET("/option", controller.GetOptions)
		adminAuth.PUT("/option", controller.UpdateOption)

		statRouter := adminAuth.Group("/stat")
		{
			statRouter.GET("/summary", controller.GetStatSummary)
			statRouter.GET("/ip", controller.GetIPs)
			statRouter.GET("/url", controller.GetURLs)
			statRouter.GET("/req", controller.GetReqs)
			statRouter.DELETE("", controller.ClearStats)
		}
	}
}
