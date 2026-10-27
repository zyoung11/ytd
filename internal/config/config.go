package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Config 是 config.json 的结构，保存 yt-dlp 所需的浏览器 cookie 来源
type Config struct {
	CookiesFromBrowser string `json:"cookies_from_browser"`
}

// Load 读取 config.json，优先查找可执行文件所在目录，其次当前工作目录，文件不存在时返回零配置
func Load() (Config, error) {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}

	for _, dir := range dirs {
		path := filepath.Join(dir, "config.json")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var cfg Config
		if err := json.Unmarshal(data, &cfg); err != nil {
			return Config{}, fmt.Errorf("解析 %s 失败: %w", path, err)
		}
		return cfg, nil
	}
	return Config{}, nil
}
