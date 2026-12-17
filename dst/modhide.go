package dst

import (
	"dst-management-platform-api/cache"
	"dst-management-platform-api/constant"
	"dst-management-platform-api/logger"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// 模组隐藏模式：
//   - auto: 自动隐藏所有不需要客户端下载的模组（all_clients_require_mod != true）
//   - hide: 强制隐藏所有模组（包括 all_clients_require_mod = true）
//   - off:  取消隐藏，恢复模组在服务器列表中的显示
const (
	ModHideAuto = "auto"
	ModHideHide = "hide"
	ModHideOff  = "off"
)

const (
	clientOnlyTrueLine    = "client_only_mod = true"
	serverOnlyFalseLine   = "server_only_mod = false"
	serverFilterEmptyLine = "server_filter_tags = {}"
)

var (
	modHideGlobalMutex        sync.Mutex
	allClientsRequireTrueRe   = regexp.MustCompile(`^[ \t]*all_clients_require_mod[ \t]*=[ \t]*true\b`)
	clientOnlyModLineRe       = regexp.MustCompile(`^([ \t]*client_only_mod[ \t]*=[ \t]*)(true|false)(.*)$`)
	serverOnlyModLineRe       = regexp.MustCompile(`^([ \t]*server_only_mod[ \t]*=[ \t]*)(true|false)(.*)$`)
	serverFilterTagsModLineRe = regexp.MustCompile(`^([ \t]*server_filter_tags[ \t]*=[ \t]*)\{[^}]*\}(.*)$`)
	modHideAnchorLineRe       = regexp.MustCompile(`^[ \t]*(all_clients_require_mod|api_version|dst_compatible)[ \t]*=`)
)

// ModHideResult 一次模组隐藏/恢复操作的结果。
type ModHideResult struct {
	GameDir string   `json:"gameDir"`
	Mode    string   `json:"mode"`
	Hidden  []string `json:"hidden"`
	Shown   []string `json:"shown,omitempty"`
	Skipped []string `json:"skipped"`
	Errors  []string `json:"errors,omitempty"`
}

// ParsedModHideMode 将旧版布尔值/空值统一为三种模式；非法值原样返回（调用方应校验）。
func ParseModHideMode(mode string) string {
	normalized := strings.ToLower(strings.TrimSpace(mode))
	switch normalized {
	case "", "auto", "true":
		return ModHideAuto
	case "hide":
		return ModHideHide
	case "off", "false":
		return ModHideOff
	default:
		return normalized
	}
}

// NormalizeModHideMode 返回合法的隐藏模式，空值/非法值回退为 auto。
func NormalizeModHideMode(mode string) string {
	parsed := ParseModHideMode(mode)
	if parsed == ModHideHide || parsed == ModHideOff || parsed == ModHideAuto {
		return parsed
	}
	return ModHideAuto
}

// IsValidModHideMode 判断模式是否合法（兼容旧版 bool 字符串）。
func IsValidModHideMode(mode string) bool {
	parsed := ParseModHideMode(mode)
	return parsed == ModHideAuto || parsed == ModHideHide || parsed == ModHideOff
}

func modHideGameDir() string {
	return filepath.Clean(filepath.Join(cache.CurrentDir, constant.GameMainPath))
}

func collectModInfoFiles(gameDir, ugcPath, clusterName string) []string {
	patterns := []string{
		filepath.Join(gameDir, "mods", "*", "modinfo.lua"),
	}
	if ugcPath != "" {
		patterns = append(patterns, filepath.Join(ugcPath, "*", "content", "322330", "*", "modinfo.lua"))
	}
	if clusterName != "" {
		stageDir := filepath.Join(cache.CurrentDir, constant.DmpFiles, "mods", "ugc", clusterName)
		patterns = append(patterns,
			filepath.Join(stageDir, "steamapps", "workshop", "content", "322330", "*", "modinfo.lua"),
			filepath.Join(stageDir, "workshop", "content", "322330", "*", "modinfo.lua"),
		)
	}
	userModsDir := filepath.Join(cache.CurrentDir, constant.UserModsPath)
	patterns = append(patterns,
		filepath.Join(userModsDir, "*", "ugc", "*", "modinfo.lua"),
		filepath.Join(userModsDir, "*", "not_ugc", "workshop-*", "modinfo.lua"),
	)

	seen := map[string]bool{}
	var files []string
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, path := range matches {
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			abs, err := filepath.Abs(path)
			if err != nil {
				abs = path
			}
			if seen[abs] {
				continue
			}
			seen[abs] = true
			files = append(files, filepath.Clean(path))
		}
	}
	sort.Strings(files)
	return files
}

func isModInfoCommentLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "--")
}

func readModInfoLines(path string) (info os.FileInfo, original string, lines []string, crlf bool, err error) {
	info, err = os.Stat(path)
	if err != nil {
		return nil, "", nil, false, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", nil, false, err
	}
	original = string(raw)
	crlf = strings.Contains(original, "\r\n")
	content := strings.ReplaceAll(original, "\r\n", "\n")
	return info, original, strings.Split(content, "\n"), crlf, nil
}

func writeModInfoLines(path string, info os.FileInfo, original string, lines []string, crlf bool) (string, error) {
	updated := strings.Join(lines, "\n")
	if crlf {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}
	if updated == original {
		return "unchanged", nil
	}
	if err := writeFileAtomic(path, []byte(updated), info.Mode().Perm()); err != nil {
		return "", err
	}
	return "changed", nil
}

// hideModInfoFile 返回 changed / unchanged / skipped。
// force 为 true 时，all_clients_require_mod = true 的模组也会被隐藏。
func hideModInfoFile(path string, force bool) (string, error) {
	info, original, lines, crlf, err := readModInfoLines(path)
	if err != nil {
		return "", err
	}

	if !force {
		for _, line := range lines {
			if isModInfoCommentLine(line) {
				continue
			}
			if allClientsRequireTrueRe.MatchString(line) {
				return "skipped", nil
			}
		}
	}

	hasClientOnly := false
	hasServerOnly := false
	hasFilterTags := false
	for i, line := range lines {
		if isModInfoCommentLine(line) {
			continue
		}
		if m := clientOnlyModLineRe.FindStringSubmatch(line); m != nil {
			hasClientOnly = true
			lines[i] = m[1] + "true" + m[3]
			continue
		}
		if m := serverOnlyModLineRe.FindStringSubmatch(line); m != nil {
			hasServerOnly = true
			lines[i] = m[1] + "false" + m[3]
			continue
		}
		if m := serverFilterTagsModLineRe.FindStringSubmatch(line); m != nil {
			hasFilterTags = true
			lines[i] = m[1] + "{}" + m[2]
		}
	}

	var missing []string
	if !hasClientOnly {
		missing = append(missing, clientOnlyTrueLine)
	}
	if !hasServerOnly {
		missing = append(missing, serverOnlyFalseLine)
	}
	if !hasFilterTags {
		missing = append(missing, serverFilterEmptyLine)
	}
	if len(missing) > 0 {
		anchor := -1
		bestPriority := 0
		for i, line := range lines {
			if isModInfoCommentLine(line) || !modHideAnchorLineRe.MatchString(line) {
				continue
			}
			priority := 1
			if strings.Contains(line, "api_version") {
				priority = 2
			} else if strings.Contains(line, "all_clients_require_mod") {
				priority = 3
			}
			if priority > bestPriority {
				bestPriority = priority
				anchor = i
			}
		}
		insertAt := 0
		if anchor >= 0 {
			insertAt = anchor + 1
		}
		newLines := make([]string, 0, len(lines)+len(missing))
		newLines = append(newLines, lines[:insertAt]...)
		newLines = append(newLines, missing...)
		newLines = append(newLines, lines[insertAt:]...)
		lines = newLines
	}

	return writeModInfoLines(path, info, original, lines, crlf)
}

// showModInfoFile 恢复模组为可见状态；不凭空补写原本不存在的字段。
func showModInfoFile(path string) (string, error) {
	info, original, lines, crlf, err := readModInfoLines(path)
	if err != nil {
		return "", err
	}
	for i, line := range lines {
		if isModInfoCommentLine(line) {
			continue
		}
		if m := clientOnlyModLineRe.FindStringSubmatch(line); m != nil {
			lines[i] = m[1] + "false" + m[3]
			continue
		}
		if m := serverOnlyModLineRe.FindStringSubmatch(line); m != nil {
			lines[i] = m[1] + "false" + m[3]
			continue
		}
		if m := serverFilterTagsModLineRe.FindStringSubmatch(line); m != nil {
			lines[i] = m[1] + "{}" + m[2]
		}
	}
	return writeModInfoLines(path, info, original, lines, crlf)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".modinfo-hide-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// ApplyModHide 按房间当前 hide_mods 模式扫描本地模组、ugc_mods 与 workshop 缓存，
// 应用或恢复 modinfo.lua 中的隐藏标记。铁律：只改 modinfo.lua，不删除
// modoverrides.lua 中的模组；隐藏不等于卸载。
func (g *Game) ApplyModHide() ModHideResult {
	if cache.OsType == constant.Darwin {
		return ModHideResult{Mode: ModHideOff}
	}

	modHideGlobalMutex.Lock()
	defer modHideGlobalMutex.Unlock()

	mode := ModHideAuto
	if g != nil && g.setting != nil {
		mode = NormalizeModHideMode(g.setting.HideMods)
	}
	gameDir := modHideGameDir()
	result := ModHideResult{GameDir: gameDir, Mode: mode}
	if g == nil || g.room == nil || g.setting == nil {
		result.Errors = append(result.Errors, "房间配置未初始化")
		return result
	}

	files := collectModInfoFiles(gameDir, g.ugcPath, g.clusterName)
	if mode == ModHideOff {
		for _, path := range files {
			action, err := showModInfoFile(path)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", path, err))
				logger.Logger.Warnf("取消隐藏模组失败: %s: %v", path, err)
				continue
			}
			if action == "changed" {
				result.Shown = append(result.Shown, path)
				logger.Logger.Infof("已取消隐藏模组: %s", path)
			}
		}
		return result
	}

	force := mode == ModHideHide
	for _, path := range files {
		action, err := hideModInfoFile(path, force)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", path, err))
			logger.Logger.Warnf("隐藏模组失败: %s: %v", path, err)
			continue
		}
		switch action {
		case "changed":
			result.Hidden = append(result.Hidden, path)
			logger.Logger.Infof("已隐藏模组: %s (mode=%s)", path, mode)
		case "skipped":
			result.Skipped = append(result.Skipped, path)
			logger.Logger.Debugf("跳过需要客户端模组（all_clients_require_mod=true）: %s", path)
		}
	}
	if len(result.Errors) > 0 {
		logger.Logger.Warnf("模组隐藏完成但有错误, roomID: %d, mode: %s, errors: %d", g.room.ID, mode, len(result.Errors))
	} else {
		logger.Logger.Debugf("模组隐藏完成, roomID: %d, mode: %s, hidden: %d, skipped: %d", g.room.ID, mode, len(result.Hidden), len(result.Skipped))
	}
	return result
}

// ApplyModHideSafe 用于启动/保存等关键路径：失败只记日志，不阻塞游戏操作。
func (g *Game) ApplyModHideSafe() {
	result := g.ApplyModHide()
	if len(result.Errors) > 0 {
		logger.Logger.Warnf("模组隐藏存在失败项, mode: %s, errors: %v", result.Mode, result.Errors)
	}
}
