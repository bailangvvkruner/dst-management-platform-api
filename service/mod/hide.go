package mod

import (
	"dst-management-platform-api/constant"
	"dst-management-platform-api/database/dao"
	"dst-management-platform-api/dst"
	"dst-management-platform-api/logger"
	"dst-management-platform-api/service"
	"strconv"
	"strings"
)

// ModHideMode 获取房间当前的模组隐藏模式。
func (s *Service) ModHideMode(actor service.Actor, roomID int) service.Result {
	if roomID <= 0 || !s.hasPermission(actor, strconv.Itoa(roomID)) {
		return service.Fail(constant.CodeModNoPermission)
	}

	_, _, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Errorf("获取基本信息失败, err: %v", err)
		return service.Fail(constant.CodeModDBError)
	}

	mode := dst.NormalizeModHideMode(roomSetting.HideMods)
	return service.Success(map[string]string{"mode": mode})
}

// SetModHideMode 修改房间的模组隐藏模式并立即应用。
func (s *Service) SetModHideMode(actor service.Actor, roomID int, mode string) service.Result {
	if roomID <= 0 || !s.hasPermission(actor, strconv.Itoa(roomID)) {
		return service.Fail(constant.CodeModNoPermission)
	}

	rawMode := strings.ToLower(strings.TrimSpace(mode))
	if !dst.IsValidModHideMode(rawMode) {
		logger.Logger.Infof("请求参数错误: 不支持的隐藏模组模式 %q, api: %s", mode, actor.Path)
		return service.Fail(constant.CodeModBadRequest)
	}
	normalized := dst.NormalizeModHideMode(rawMode)

	s.modWriteMutex.Lock()
	defer s.modWriteMutex.Unlock()

	room, worlds, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Errorf("获取基本信息失败, err: %v", err)
		return service.Fail(constant.CodeModDBError)
	}

	oldMode := dst.NormalizeModHideMode(roomSetting.HideMods)
	roomSetting.HideMods = normalized
	if s.roomSettingDao == nil {
		logger.Logger.Error("房间设置 DAO 未初始化")
		return service.Fail(constant.CodeModDBError)
	}
	if err = s.roomSettingDao.UpdateRoomSetting(roomSetting); err != nil {
		logger.Logger.Errorf("保存隐藏模组模式失败, roomID: %d, err: %v", roomID, err)
		return service.Fail(constant.CodeModDBError)
	}

	game := dst.NewGameController(room, worlds, roomSetting, actor.Lang)
	result := game.ApplyModHide()
	if len(result.Errors) > 0 {
		logger.Logger.Warnf("应用隐藏模组模式存在失败项, roomID: %d, mode: %s, errors: %v", roomID, normalized, result.Errors)
	}
	logger.Logger.Infof("模组隐藏模式已更新, roomID: %d, %s -> %s, hidden: %d, shown: %d, skipped: %d",
		roomID, oldMode, normalized, len(result.Hidden), len(result.Shown), len(result.Skipped))

	return service.Success(map[string]any{
		"mode":    normalized,
		"hidden":  len(result.Hidden),
		"shown":   len(result.Shown),
		"skipped": len(result.Skipped),
		"errors":  result.Errors,
	})
}

// applyModHide 重新读取房间设置并应用模组隐藏；失败只记日志，不阻塞模组配置保存。
func (s *Service) applyModHide(roomID int) {
	if roomID <= 0 {
		return
	}
	room, worlds, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Warnf("重新应用模组隐藏失败，获取基本信息失败, roomID: %d, err: %v", roomID, err)
		return
	}
	game := dst.NewGameController(room, worlds, roomSetting, "")
	result := game.ApplyModHide()
	if len(result.Errors) > 0 {
		logger.Logger.Warnf("重新应用模组隐藏存在失败项, roomID: %d, mode: %s, errors: %v", roomID, result.Mode, result.Errors)
	}
}
