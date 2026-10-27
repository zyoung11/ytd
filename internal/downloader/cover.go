package downloader

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

// DownloadCoverDefault 使用 yt-dlp 默认逻辑下载封面
func (d *Downloader) DownloadCoverDefault(rawURL string) error {
	ytDlp, err := ytDlpPath()
	if err != nil {
		return err
	}

	args := d.ytDlpArgs(rawURL, "--skip-download", "--write-thumbnail")
	out, err := exec.Command(ytDlp, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n命令输出: %s", err, string(out))
	}
	return nil
}

// DownloadCoverDirect 直接下载封面 URL 到指定文件名
func DownloadCoverDirect(thumbnailURL, filename string) error {
	resp, err := http.Get(thumbnailURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(file, resp.Body)
	return err
}

// CoverExt 从封面 URL 猜测图片扩展名，猜不到时默认 jpg
func CoverExt(thumbnailURL string) string {
	if strings.Contains(thumbnailURL, ".webp") {
		return ".webp"
	}
	if strings.Contains(thumbnailURL, ".png") {
		return ".png"
	}
	return ".jpg"
}
