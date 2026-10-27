package downloader

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	logger "ytd/internal/log"
)

var l = logger.Logger{}

// Format 是 yt-dlp 输出的单个媒体流格式信息
type Format struct {
	FormatID       string `json:"format_id"`
	Ext            string `json:"ext"`
	Resolution     string `json:"resolution"`
	FormatNote     string `json:"format_note"`
	VCodec         string `json:"vcodec"`
	ACodec         string `json:"acodec"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	VBR            any    `json:"vbr"`
	ABR            any    `json:"abr"`
	Filesize       any    `json:"filesize"`
	FilesizeApprox any    `json:"filesize_approx"`
}

// Size 返回格式的文件大小，优先精确值，缺失时回退估算值
func (f *Format) Size() int64 {
	if f == nil {
		return -1
	}
	switch v := f.Filesize.(type) {
	case float64:
		return int64(v)
	}
	switch v := f.FilesizeApprox.(type) {
	case float64:
		return int64(v)
	}
	return -1
}

// SubFmt 是字幕文件的一种可下载格式
type SubFmt struct {
	Ext  string `json:"ext"`
	URL  string `json:"url"`
	Name string `json:"name"`
}

// ThumbInfo 是视频封面的元信息
type ThumbInfo struct {
	ID         string `json:"id"`
	URL        string `json:"url"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Preference int    `json:"preference"`
	Resolution string `json:"resolution"`
}

// Info 是 yt-dlp 输出的视频元信息
type Info struct {
	Title      string              `json:"title"`
	Formats    []Format            `json:"formats"`
	Subtitles  map[string][]SubFmt `json:"subtitles"`
	Thumbnails []ThumbInfo         `json:"thumbnails"`
}

// Downloader 封装 yt-dlp 与 ffmpeg 的调用
type Downloader struct {
	cookiesFromBrowser string
}

// New 创建 Downloader，cookiesFromBrowser 是传给 yt-dlp --cookies-from-browser 的值，留空表示不使用
func New(cookiesFromBrowser string) *Downloader {
	return &Downloader{cookiesFromBrowser: cookiesFromBrowser}
}

// IsBilibili 判断 URL 是否指向 B 站
func IsBilibili(rawURL string) bool {
	u := strings.ToLower(rawURL)
	return strings.Contains(u, "bilibili.com") || strings.Contains(u, "b23.tv")
}

func (d *Downloader) ytDlpArgs(rawURL string, extra ...string) []string {
	args := []string{"--no-warnings"}
	if IsBilibili(rawURL) && d.cookiesFromBrowser != "" {
		args = append(args, "--cookies-from-browser", d.cookiesFromBrowser)
	}
	args = append(args, extra...)
	return append(args, rawURL)
}

func ytDlpPath() (string, error) {
	path, err := exec.LookPath("yt-dlp")
	if err != nil {
		return "", fmt.Errorf("未找到 yt-dlp，请确保已安装并添加到系统 PATH: %w", err)
	}
	return path, nil
}

func ffmpegPath() (string, error) {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("未找到 ffmpeg，请确保已安装并添加到系统 PATH: %w", err)
	}
	return path, nil
}

// GetInfo 获取视频元信息，B 站需要额外开启字幕提取才能拿到字幕列表
func (d *Downloader) GetInfo(rawURL string) (*Info, error) {
	ytDlp, err := ytDlpPath()
	if err != nil {
		return nil, err
	}

	args := d.ytDlpArgs(rawURL, "-j", "--simulate", "--write-subs")
	output, err := exec.Command(ytDlp, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("获取视频信息失败: %w", err)
	}

	var info Info
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, fmt.Errorf("解析视频信息失败: %w", err)
	}
	return &info, nil
}

// FindBestVideo 选出分辨率最高、同分辨率下码率最高的纯视频流
func FindBestVideo(formats []Format) *Format {
	var best *Format
	for i := range formats {
		f := &formats[i]
		if f.VCodec == "" || f.VCodec == "none" || f.Height <= 0 {
			continue
		}
		if best == nil ||
			f.Height > best.Height ||
			(f.Height == best.Height && Numeric(f.VBR) > Numeric(best.VBR)) {
			best = f
		}
	}
	return best
}

// FindBestAudio 选出码率最高的纯音频流
func FindBestAudio(formats []Format) *Format {
	var best *Format
	for i := range formats {
		f := &formats[i]
		if f.ACodec == "" || f.ACodec == "none" {
			continue
		}
		if f.VCodec != "" && f.VCodec != "none" {
			continue
		}
		if best == nil || Numeric(f.ABR) > Numeric(best.ABR) {
			best = f
		}
	}
	return best
}

// Numeric 从 yt-dlp 的 JSON 数值字段取出 float64，非数值返回 0
func Numeric(v any) float64 {
	switch val := v.(type) {
	case float64:
		return val
	}
	return 0
}
