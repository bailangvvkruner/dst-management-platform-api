package mod

import (
	"dst-management-platform-api/constant"
	"dst-management-platform-api/logger"
	"dst-management-platform-api/middleware"
	"dst-management-platform-api/service"

	"github.com/gin-gonic/gin"
)

// modHideModeGet 获取房间当前的模组隐藏模式
func (h *Handler) modHideModeGet(c *gin.Context) {
	type ReqForm struct {
		RoomID int `json:"roomID" form:"roomID"`
	}
	var reqForm ReqForm
	if err := c.ShouldBindQuery(&reqForm); err != nil {
		logger.Logger.Infof("请求参数错误: %v, api: %s", err, c.Request.URL.Path)
		message.Respond(c, service.Fail(constant.CodeModBadRequest))
		return
	}

	message.Respond(c, h.svc.ModHideMode(middleware.Actor(c), reqForm.RoomID))
}

// modHideModePut 修改房间的模组隐藏模式并立即应用
func (h *Handler) modHideModePut(c *gin.Context) {
	type ReqForm struct {
		RoomID int    `json:"roomID"`
		Mode   string `json:"mode"`
	}
	var reqForm ReqForm
	if err := c.ShouldBindJSON(&reqForm); err != nil {
		logger.Logger.Infof("请求参数错误: %v, api: %s", err, c.Request.URL.Path)
		message.Respond(c, service.Fail(constant.CodeModBadRequest))
		return
	}

	message.Respond(c, h.svc.SetModHideMode(middleware.Actor(c), reqForm.RoomID, reqForm.Mode))
}
