package fileops

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	logger "ytd/internal/log"
)

var l = logger.Logger{}

var downloadExts = map[string]bool{
	".srt": true, ".mp3": true, ".mp4": true, ".mkv": true,
	".webp": true, ".png": true, ".jpg": true, ".jpeg": true,
}

var renameExts = map[string]bool{
	".srt": true, ".mp4": true, ".mkv": true,
}

var coverExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true,
}

// Snapshot 返回当前工作目录下的文件名集合，用于事后识别本次下载新产生的文件
func Snapshot() map[string]bool {
	names := make(map[string]bool)
	entries, err := os.ReadDir(".")
	if err != nil {
		return names
	}
	for _, e := range entries {
		if !e.IsDir() {
			names[e.Name()] = true
		}
	}
	return names
}

// NewFiles 返回快照之后出现在工作目录中、且扩展名属于下载产物的文件列表
func NewFiles(snapshot map[string]bool) []string {
	var files []string
	entries, err := os.ReadDir(".")
	if err != nil {
		return files
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if snapshot[name] {
			continue
		}
		if !downloadExts[strings.ToLower(filepath.Ext(name))] {
			continue
		}
		files = append(files, name)
	}
	return files
}

// SanitizeTitle 将标题中的非法文件名字符替换为下划线
func SanitizeTitle(title string) string {
	replacer := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_",
		"*", "_", "?", "_", "\"", "_",
		"<", "_", ">", "_", "|", "_",
	)
	return replacer.Replace(title)
}

// RenameDownloaded 清理字幕与视频文件名中的 yt-dlp 标记，返回重命名后的文件列表
func RenameDownloaded(files []string) []string {
	result := make([]string, 0, len(files))
	for _, oldName := range files {
		if !renameExts[strings.ToLower(filepath.Ext(oldName))] {
			result = append(result, oldName)
			continue
		}
		newName := cleanFileName(oldName)
		if newName == "" || newName == oldName {
			result = append(result, oldName)
			continue
		}
		if err := os.Rename(oldName, newName); err != nil {
			l.Error("重命名 " + oldName + " 出错: " + err.Error())
			result = append(result, oldName)
			continue
		}
		l.Success("重命名: " + oldName + " -> " + newName)
		result = append(result, newName)
	}
	return result
}

// RenameCover 清理封面文件名中的分辨率标记，返回重命名后的文件列表
func RenameCover(files []string) []string {
	result := make([]string, 0, len(files))
	for _, oldName := range files {
		if !coverExts[strings.ToLower(filepath.Ext(oldName))] || !strings.Contains(oldName, "thumbnail") {
			result = append(result, oldName)
			continue
		}
		newName := cleanCoverFileName(oldName)
		if newName == oldName {
			result = append(result, oldName)
			continue
		}
		if err := os.Rename(oldName, newName); err != nil {
			l.Error("重命名封面 " + oldName + " 出错: " + err.Error())
			result = append(result, oldName)
			continue
		}
		l.Success("重命名封面: " + oldName + " -> " + newName)
		result = append(result, newName)
	}
	return result
}

func cleanFileName(filename string) string {
	base := filepath.Base(filename)
	ext := filepath.Ext(base)
	nameOnly := strings.TrimSuffix(base, ext)

	lastBracket := strings.LastIndex(nameOnly, "[")
	if lastBracket == -1 {
		return filename
	}
	closeBracket := strings.Index(nameOnly[lastBracket:], "]")
	if closeBracket == -1 {
		return filename
	}

	before := strings.TrimSpace(nameOnly[:lastBracket])
	after := strings.TrimPrefix(strings.TrimSpace(nameOnly[lastBracket+closeBracket+1:]), ".")

	if before == "" && after == "" {
		return filename
	}
	newName := before
	if newName == "" {
		newName = after
	}
	newName += ext
	return filepath.Join(filepath.Dir(filename), newName)
}

func cleanCoverFileName(filename string) string {
	ext := filepath.Ext(filename)
	name := strings.TrimSuffix(filename, ext)

	bracketStart := strings.Index(name, "[")
	if bracketStart == -1 {
		return filename
	}

	bracketEnd := strings.Index(name, "]")
	if bracketEnd == -1 || bracketEnd <= bracketStart {
		return filename
	}

	resolutionInfo := name[bracketStart+1 : bracketEnd]
	baseName := strings.TrimSpace(name[:bracketStart])

	if resolutionInfo != "" {
		return baseName + "_" + resolutionInfo + ext
	}
	return baseName + ext
}

// MoveTo 将指定文件移动到目标目录，目标目录不存在时自动创建
func MoveTo(files []string, dstDir string) error {
	dstDir = filepath.Clean(dstDir)

	if _, err := os.Stat(dstDir); os.IsNotExist(err) {
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return fmt.Errorf("创建目标目录失败: %w", err)
		}
	}

	for _, name := range files {
		srcPath, err := filepath.Abs(name)
		if err != nil {
			return fmt.Errorf("获取 %s 绝对路径失败: %w", name, err)
		}
		dstPath := filepath.Join(dstDir, filepath.Base(name))

		if srcPath == dstPath {
			continue
		}

		if err := moveFile(srcPath, dstPath); err != nil {
			return fmt.Errorf("移动 %s 失败: %w", name, err)
		}
	}
	return nil
}

func moveFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}

	out, err := os.Create(dst)
	if err != nil {
		in.Close()
		return err
	}

	_, copyErr := io.Copy(out, in)

	in.Close()
	out.Close()

	if copyErr != nil {
		os.Remove(dst)
		return copyErr
	}

	return removeWithRetry(src)
}

// removeWithRetry 删除文件并在被占用时短暂重试，对抗杀毒软件或索引服务的延迟释放
func removeWithRetry(path string) error {
	for range 5 {
		if err := os.Remove(path); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("无法删除源文件 %s: 仍被占用", path)
}

// RemoveNulArtifact 删除 Windows 上意外产生的名为 nul 的残留文件
func RemoveNulArtifact() {
	os.Remove("nul")
}
