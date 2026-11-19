package skill

import "github.com/gin-gonic/gin"

// RegisterRoutes 注册技能用户侧路由。
func (m *Module) RegisterRoutes(authRequired *gin.RouterGroup) {
	authRequired.GET("/skills", m.Handler.ListVisibleSkills)
	authRequired.GET("/skills/mine", m.Handler.ListMySkills)
	authRequired.POST("/skills/mine", m.Handler.CreateMySkill)
	authRequired.POST("/skills/mine/imports", m.Handler.StageMySkillImport)
	authRequired.POST("/skills/mine/imports/preview", m.Handler.PreviewMySkillImport)
	authRequired.POST("/skills/mine/imports/confirm", m.Handler.ConfirmMySkillImport)
	authRequired.GET("/skills/mine/:id/files", m.Handler.ListMySkillFiles)
	authRequired.GET("/skills/mine/:id/files/download", m.Handler.DownloadMySkillFile)
	authRequired.PATCH("/skills/mine/:id", m.Handler.PatchMySkill)
	authRequired.DELETE("/skills/mine/:id", m.Handler.DeleteMySkill)
	authRequired.GET("/skills/:id", m.Handler.GetVisibleSkill)
}

// RegisterAdminRoutes 注册技能管理路由。
func (m *Module) RegisterAdminRoutes(adminGroup *gin.RouterGroup) {
	adminGroup.GET("/skills", m.Handler.ListAdminSkills)
	adminGroup.POST("/skills", m.Handler.CreateAdminSkill)
	// ZIP 导入：暂存 → 预览 → 确认，安装为全局内置技能
	adminGroup.POST("/skills/imports", m.Handler.StageAdminSkillImport)
	adminGroup.POST("/skills/imports/preview", m.Handler.PreviewAdminSkillImport)
	adminGroup.POST("/skills/imports/confirm", m.Handler.ConfirmAdminSkillImport)
	adminGroup.GET("/skills/:id/files", m.Handler.ListAdminSkillFiles)
	adminGroup.GET("/skills/:id/files/download", m.Handler.DownloadAdminSkillFile)
	adminGroup.PATCH("/skills/:id", m.Handler.PatchAdminSkill)
	adminGroup.DELETE("/skills/:id", m.Handler.DeleteAdminSkill)
}
