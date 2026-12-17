package httpapi

import (
	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http/handler"
)

func registerAuthRoutes(group *gin.RouterGroup, h *handler.AuthHandler) {
	group.POST("/login", h.Login)
	group.POST("/register", h.Register)
	group.GET("/send-otp", h.SendOTP)
	group.POST("/verify-otp", h.VerifyOTP)
	group.POST("/resend-otp", h.ResendOTP)
	group.POST("/forgot-password", h.ForgotPassword)
	group.POST("/reset-password", h.ResetPassword)
}

func registerUserRoutes(group *gin.RouterGroup, h *handler.UserHandler) {
	group.GET("/home", h.Home)
	group.GET("/change-password", h.GetChangePassword)
	group.POST("/change-password", h.ChangePassword)
}

func registerAdminHomeRoutes(group *gin.RouterGroup, h *handler.AdminHandler) {
	group.GET("/home", h.Home)
	group.GET("/change-password", h.GetChangePassword)
	group.POST("/change-password", h.ChangePassword)
}

func registerAdminUserRoutes(group *gin.RouterGroup, h *handler.AdminHandler) {
	group.GET("", h.ListUsers)
	group.POST("/add", h.AddUser)
	group.POST("/delete/:id", h.DeleteUser)
	group.POST("/deactivate/:id", h.DeactivateUser)
	group.POST("/edit/:id", h.EditUser)
	group.GET("/edit/:id", h.GetUserForEdit)
	group.POST("/activate/:id", h.ActivateUser)
	group.GET("/resident-info/:userId", h.ResidentInfo)
	group.POST("/batch/delete", h.BatchDelete)
	group.POST("/batch/activate", h.BatchActivate)
}

func registerInternalRoutes(
	group *gin.RouterGroup,
	users *handler.InternalUserHandler,
	residents *handler.InternalResidentHandler,
) {
	userRoutes := group.Group("/users")
	userRoutes.GET("", users.List)
	userRoutes.GET("/by-username/:name", users.GetByUsername)
	userRoutes.GET("/:id", users.GetByID)
	userRoutes.POST("", users.Create)
	userRoutes.PUT("/:id", users.Update)
	userRoutes.DELETE("/:id", users.Delete)
	userRoutes.POST("/:id/activate", users.Activate)
	userRoutes.POST("/:id/deactivate", users.Deactivate)

	residentRoutes := group.Group("/residents")
	residentRoutes.GET("", residents.List)
	residentRoutes.GET("/by-user/:userId", residents.GetByUser)
	residentRoutes.GET("/:id", residents.GetByID)
	residentRoutes.POST("/batch-get", residents.BatchGet)
}
