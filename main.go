package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/schollz/progressbar/v3"
	winfilepicker "github.com/zyoung11/GO-WinFilePicker"
)

type logger struct{}

func (logger) Prompt(msg string) {
	fmt.Println("[?] " + msg)
}

func (logger) Input(msg string) {
	fmt.Print("[>] " + msg)
}

func (logger) Info(msg string) {
	fmt.Println("[i] " + msg)
}

func (logger) Success(msg string) {
	fmt.Println("[+] " + msg)
}

func (logger) Warn(msg string) {
	fmt.Println("[!] " + msg)
}

func (logger) Error(msg string) {
	fmt.Println("[-] " + msg)
}

var l logger

type ytDlpInfo struct {
	Title     string              `json:"title"`
	Formats   []ytDlpFormat       `json:"formats"`
	Subtitles map[string][]SubFmt `json:"subtitles"`
}

type SubFmt struct {
	Ext  string `json:"ext"`
	URL  string `json:"url"`
	Name string `json:"name"`
}

type ytDlpFormat struct {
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

type ThumbInfo struct {
	ID         string `json:"id"`
	URL        string `json:"url"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Preference int    `json:"preference"`
	Resolution string `json:"resolution"`
}

func clearScreen() {
	fmt.Print("\033[H\033[2J")
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func aspectRatio(w, h int) string {
	d := gcd(w, h)
	return fmt.Sprintf("%d:%d", w/d, h/d)
}

func main() {
	os.Remove("nul")

	info := []string{
		"视频",
		"字幕",
		"封面",
	}
	for {
		clearScreen()
		l.Prompt("请选择要下载的内容")
		choice, err := Choose("", info)
		if err != nil {
			log.Fatal(err)
		}
		switch choice {
		case "视频":
			videoURL := url()
			clearScreen()
			if downloadVideo(videoURL) {
				moveFiles()
			}
		case "字幕":
			subURL := url()
			clearScreen()
			if checkAndDownloadSubtitles(subURL) {
				moveFiles()
			}
		case "封面":
			coverURL := url()
			clearScreen()
			if checkAndDownloadCover(coverURL) {
				moveFiles()
			}
		}
	}
}

func url() string {
	l.Input("请输入YouTube视频URL: ")
	reader := bufio.NewReader(os.Stdin)
	u, err := reader.ReadString('\n')
	if err != nil {
		l.Error("读取输入出错: " + err.Error())
	}
	u = strings.TrimSpace(u)
	if u == "" {
		l.Warn("URL不能为空，请重新输入")
	}
	return u
}

func getSystemYtDlp() (string, error) {
	path, err := lookPath("yt-dlp")
	if err != nil {
		return "", fmt.Errorf("未找到 yt-dlp，请确保已安装并添加到系统 PATH: %w", err)
	}
	return path, nil
}

func lookPath(name string) (string, error) {
	return execLookPath(name)
}

func execLookPath(name string) (string, error) {
	return exec.LookPath(name)
}

func downloadVideo(videoURL string) bool {
	info, err := getVideoInfo(videoURL)
	if err != nil {
		l.Error("获取视频信息出错: " + err.Error())
		return false
	}

	bestVideo := findBestVideo(info.Formats)
	bestAudio := findBestAudio(info.Formats)

	if bestVideo == nil && bestAudio == nil {
		l.Warn("未找到可用的流")
		return false
	}

	l.Prompt("请选择下载类型")
	dlType, err := Choose("", []string{"视频+音频", "纯音频"})
	if err != nil {
		l.Warn("操作已取消")
		return false
	}

	if dlType == "纯音频" {
		return downloadAudioOnly(videoURL)
	}

	if bestVideo == nil {
		l.Warn("未找到可用的视频流")
		return false
	}
	if bestAudio == nil {
		l.Warn("未找到可用的音频流，将仅下载视频")
	}

	videoVBR := getNumeric(bestVideo.VBR)
	audioABR := getNumeric(bestAudio.ABR)

	l.Info("已自动选择最高规格的流:")
	fmt.Println()
	l.Info(fmt.Sprintf("  视频流: ID=%s | %s | %dx%d | %dkbps | 编码=%s",
		bestVideo.FormatID, bestVideo.Ext, bestVideo.Width, bestVideo.Height, int(videoVBR), bestVideo.VCodec))
	if bestAudio != nil {
		l.Info(fmt.Sprintf("  音频流: ID=%s | %s | %dkbps | 编码=%s",
			bestAudio.FormatID, bestAudio.Ext, int(audioABR), bestAudio.ACodec))
	}
	fmt.Println()

	l.Prompt("是否使用以上规格进行下载？")
	confirm, err := Choose("", []string{"是，继续", "否，返回主菜单"})
	if err != nil || confirm != "是，继续" {
		l.Info("已取消，返回主菜单")
		return false
	}

	l.Prompt("请选择输出容器格式")
	container, err := Choose("", []string{"mp4", "mkv"})
	if err != nil {
		l.Warn("操作已取消")
		return false
	}

	ytDlpPath, err := getSystemYtDlp()
	if err != nil {
		log.Fatal(err)
	}

	title := sanitizeTitle(info.Title)

	videoFile := fmt.Sprintf("%s_video.%s", title, bestVideo.Ext)
	videoSize := getFileSize(bestVideo)
	if err := downloadStream(ytDlpPath, bestVideo.FormatID, videoFile, videoSize, videoURL); err != nil {
		l.Error("下载视频流失败: " + err.Error())
		return false
	}

	var audioFile string
	if bestAudio != nil {
		audioFile = fmt.Sprintf("%s_audio.%s", title, bestAudio.Ext)
		audioSize := getFileSize(bestAudio)
		if err := downloadStream(ytDlpPath, bestAudio.FormatID, audioFile, audioSize, videoURL); err != nil {
			l.Error("下载音频流失败: " + err.Error())
			return false
		}
	}

	outputFile := fmt.Sprintf("%s_final.%s", title, container)
	l.Info("正在使用 ffmpeg 合并流...")
	if err := mergeStreams(videoFile, audioFile, outputFile, container); err != nil {
		l.Error("合并失败: " + err.Error())
		return false
	}

	os.Remove(videoFile)
	if audioFile != "" {
		os.Remove(audioFile)
	}

	l.Success("视频下载完成: " + outputFile)
	return true
}

func findBestVideo(formats []ytDlpFormat) *ytDlpFormat {
	var best *ytDlpFormat
	for _, f := range formats {
		if f.VCodec == "" || f.VCodec == "none" || f.Height <= 0 {
			continue
		}
		if best == nil ||
			f.Height > best.Height ||
			(f.Height == best.Height && getNumeric(f.VBR) > getNumeric(best.VBR)) {
			copy := f
			best = &copy
		}
	}
	return best
}

func findBestAudio(formats []ytDlpFormat) *ytDlpFormat {
	var best *ytDlpFormat
	for _, f := range formats {
		if f.ACodec == "" || f.ACodec == "none" {
			continue
		}
		if f.VCodec != "" && f.VCodec != "none" {
			continue
		}
		if best == nil || getNumeric(f.ABR) > getNumeric(best.ABR) {
			copy := f
			best = &copy
		}
	}
	return best
}

func getNumeric(v any) float64 {
	switch val := v.(type) {
	case float64:
		return val
	}
	return 0
}

func getFileSize(f *ytDlpFormat) int64 {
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

func downloadStream(ytDlpPath, formatID, outputFile string, fileSize int64, videoURL string) error {
	bar := progressbar.DefaultBytes(fileSize, "  "+formatID)
	defer bar.Close()

	cmd := exec.Command(ytDlpPath,
		"-f", formatID,
		"-o", "-",
		"--no-warnings",
		"--no-progress",
		videoURL,
	)

	outFile, err := os.Create(outputFile)
	if err != nil {
		return fmt.Errorf("创建输出文件失败: %w", err)
	}
	defer outFile.Close()

	var stderrBuf strings.Builder
	cmd.Stdout = io.MultiWriter(outFile, bar)
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		os.Remove(outputFile)
		return fmt.Errorf("%w\n%s", err, stderrBuf.String())
	}
	return nil
}

func getFFmpegPath() (string, error) {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("未找到 ffmpeg，请确保已安装并添加到系统 PATH")
	}
	return path, nil
}

func mergeStreams(videoFile, audioFile, outputFile, container string) error {
	ffmpeg, err := getFFmpegPath()
	if err != nil {
		return err
	}

	hasAudio := audioFile != ""

	buildArgs := func(videoOpt, audioOpt string) []string {
		args := []string{"-i", videoFile}
		if hasAudio {
			args = append(args, "-i", audioFile)
		}
		args = append(args, "-map", "0:v")
		args = append(args, "-c:v", videoOpt)
		if hasAudio {
			args = append(args, "-map", "1:a", "-c:a", audioOpt)
		}
		args = append(args, outputFile)
		return args
	}

	if container == "mkv" {
		args := buildArgs("copy", "copy")
		cmd := exec.Command(ffmpeg, args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("ffmpeg 合并失败 (mkv): %w\n输出: %s", err, string(out))
		}
		return nil
	}

	try := func(desc string, args []string) bool {
		cmd := exec.Command(ffmpeg, args...)
		if err := cmd.Run(); err == nil {
			return true
		}
		l.Info(desc + " 失败，尝试下一级")
		return false
	}

	if try("直接复制", buildArgs("copy", "copy")) {
		return nil
	}

	if try("视频复制 + 音频 AAC", buildArgs("copy", "aac")) {
		return nil
	}

	l.Info("使用 libx264 CRF 18 重编码视频 + AAC 音频")
	args := []string{"-i", videoFile}
	if hasAudio {
		args = append(args, "-i", audioFile)
	}
	args = append(args,
		"-map", "0:v",
		"-c:v", "libx264",
		"-preset", "fast",
		"-crf", "18",
	)
	if hasAudio {
		args = append(args, "-map", "1:a", "-c:a", "aac")
	}
	args = append(args, outputFile)

	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg 重编码合并失败: %w\n输出: %s", err, string(out))
	}
	return nil
}

func downloadAudioOnly(videoURL string) bool {
	info, err := getVideoInfo(videoURL)
	if err != nil {
		l.Error("获取视频信息出错: " + err.Error())
		return false
	}

	var audioInfos []struct {
		bitrate int
		label   string
	}
	seenABR := make(map[int]bool)

	for _, f := range info.Formats {
		if f.ACodec != "" && f.ACodec != "none" && (f.VCodec == "" || f.VCodec == "none") {
			if abr, ok := f.ABR.(float64); ok && int(abr) > 0 && !seenABR[int(abr)] {
				seenABR[int(abr)] = true
				label := fmt.Sprintf("%dkbps (%s)", int(abr), f.Ext)
				audioInfos = append(audioInfos, struct {
					bitrate int
					label   string
				}{int(abr), label})
			}
		}
	}

	if len(audioInfos) == 0 {
		l.Warn("未找到可用的音频流")
		return false
	}

	sort.Slice(audioInfos, func(i, j int) bool {
		return audioInfos[i].bitrate < audioInfos[j].bitrate
	})

	var labels []string
	for _, a := range audioInfos {
		labels = append(labels, a.label)
	}

	l.Prompt("请选择音频质量")
	selected, err := Choose("", labels)
	if err != nil {
		l.Warn("操作已取消")
		return false
	}

	var maxBitrate int
	for _, a := range audioInfos {
		if a.label == selected {
			maxBitrate = a.bitrate
			break
		}
	}

	ytDlp, err := getSystemYtDlp()
	if err != nil {
		log.Fatal(err)
	}

	formatFilter := fmt.Sprintf("bestaudio[abr<=%d]/bestaudio", maxBitrate)
	cmd := exec.Command(
		ytDlp,
		"-f", formatFilter,
		"--extract-audio",
		"--audio-format", "mp3",
		"--audio-quality", "0",
		videoURL,
	)

	l.Info("正在下载音频...")

	output, err := cmd.CombinedOutput()
	if err != nil {
		l.Error("下载音频出错: " + err.Error())
		l.Info("命令输出: " + string(output))
		return false
	}

	l.Success("音频下载完成")
	renameDownloadedFiles()
	return true
}

func getVideoInfo(url string) (*ytDlpInfo, error) {
	ytDlp, err := getSystemYtDlp()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(ytDlp, "-j", "--no-warnings", url)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("获取视频信息失败: %w", err)
	}

	var info ytDlpInfo
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, fmt.Errorf("解析视频信息失败: %w", err)
	}

	return &info, nil
}

func checkAndDownloadSubtitles(url string) bool {
	l.Info("正在获取视频信息...")

	info, err := getVideoInfo(url)
	if err != nil {
		l.Error("获取视频信息出错: " + err.Error())
		return false
	}

	type subLang struct {
		code string
		name string
	}

	var available []subLang

	for lang, fmts := range info.Subtitles {
		for _, f := range fmts {
			if f.Ext == "srt" {
				name := lang
				if f.Name != "" {
					name = f.Name
				}
				available = append(available, subLang{lang, name})
				break
			}
		}
	}

	if len(available) == 0 {
		l.Warn("未找到可用的字幕")
		return false
	}

	sort.Slice(available, func(i, j int) bool {
		return available[i].name < available[j].name
	})

	var displayLabels []string
	langMap := make(map[string]string)
	for _, s := range available {
		displayLabels = append(displayLabels, s.name)
		langMap[s.name] = s.code
	}

	l.Prompt("请选择要下载的字幕")
	selectedName, err := Choose("", displayLabels)
	if err != nil {
		l.Warn("操作已取消")
		return false
	}

	langCode := langMap[selectedName]
	l.Info("正在下载字幕: " + langCode)
	return downloadSubtitles(url, langCode)
}

func downloadSubtitles(url string, langs string) bool {
	ytDlp, err := getSystemYtDlp()
	if err != nil {
		log.Fatal(err)
	}

	cmd := exec.Command(
		ytDlp,
		"--sub-langs", langs,
		"--write-subs",
		"--write-auto-subs",
		"--convert-subs", "srt",
		"--skip-download",
		url,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		l.Error("下载字幕出错: " + err.Error())
		l.Info("命令输出: " + string(output))
		return false
	}

	l.Success("字幕下载完成")
	renameDownloadedFiles()
	return true
}

func getThumbnails(url string) ([]ThumbInfo, error) {
	ytDlp, err := getSystemYtDlp()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(ytDlp, "-j", "--no-warnings", url)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("获取视频信息失败: %w", err)
	}

	var partial struct {
		Title      string      `json:"title"`
		Thumbnails []ThumbInfo `json:"thumbnails"`
	}
	if err := json.Unmarshal(output, &partial); err != nil {
		return nil, fmt.Errorf("解析视频信息失败: %w", err)
	}

	return partial.Thumbnails, nil
}

func checkAndDownloadCover(url string) bool {
	l.Info("正在获取封面信息...")

	thumbnails, err := getThumbnails(url)
	if err != nil {
		l.Error("获取封面信息出错: " + err.Error())
		return false
	}

	if len(thumbnails) == 0 {
		l.Warn("未找到可用的封面")
		return false
	}

	type thumbOption struct {
		label string
		url   string
	}

	var options []thumbOption
	for _, t := range thumbnails {
		if t.Width <= 0 || t.Height <= 0 {
			continue
		}
		label := fmt.Sprintf("%s  %dx%d (%s)", t.ID, t.Width, t.Height, aspectRatio(t.Width, t.Height))
		options = append(options, thumbOption{label, t.URL})
	}

	if len(thumbnails) > 0 && len(options) == 0 {
		l.Warn("所有封面均缺少尺寸信息，将使用 yt-dlp 默认下载")
		return downloadCover(url, "")
	}

	options = append(options, thumbOption{"默认 (yt-dlp 自动选择)", ""})

	var displayLabels []string
	for _, o := range options {
		displayLabels = append(displayLabels, o.label)
	}

	l.Prompt("请选择要下载的封面")
	selectedLabel, err := Choose("", displayLabels)
	if err != nil {
		l.Warn("操作已取消")
		return false
	}

	var selectedURL string
	for _, o := range options {
		if o.label == selectedLabel {
			selectedURL = o.url
			break
		}
	}

	l.Info("正在下载封面: " + selectedLabel)
	return downloadCover(url, selectedURL)
}

func downloadCover(url, thumbUrls string) bool {
	if thumbUrls == "" {
		ytDlp, err := getSystemYtDlp()
		if err != nil {
			log.Fatal(err)
		}

		cmd := exec.Command(ytDlp, "--skip-download", "--write-thumbnail", url)
		output, err := cmd.CombinedOutput()
		if err != nil {
			l.Error("下载封面出错: " + err.Error())
			l.Info("命令输出: " + string(output))
			return false
		}
	} else {
		urls := strings.Split(thumbUrls, " ")
		for i, u := range urls {
			if u != "" {
				if err := downloadThumbnailDirectly(url, u, i+1); err != nil {
					l.Error(fmt.Sprintf("下载第%d个封面出错: %v", i+1, err))
				} else {
					l.Success(fmt.Sprintf("成功下载第%d个封面", i+1))
				}
			}
		}
	}

	l.Success("封面下载完成")
	renameDownloadedCoverFiles()
	return true
}

func downloadThumbnailDirectly(videoURL, thumbnailURL string, index int) error {
	ext := ".jpg"
	if strings.Contains(thumbnailURL, ".webp") {
		ext = ".webp"
	} else if strings.Contains(thumbnailURL, ".png") {
		ext = ".png"
	}

	title, _ := getVideoTitle(videoURL)
	if title == "" {
		title = "thumbnail"
	}

	filename := fmt.Sprintf("%s_thumb%d%s", title, index, ext)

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

func getVideoTitle(url string) (string, error) {
	ytDlp, err := getSystemYtDlp()
	if err != nil {
		return "", err
	}

	cmd := exec.Command(ytDlp, "-j", "--no-warnings", url)
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}

	var partial struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(output, &partial); err != nil {
		return "", err
	}

	return sanitizeTitle(partial.Title), nil
}

func sanitizeTitle(title string) string {
	replacer := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_",
		"*", "_", "?", "_", "\"", "_",
		"<", "_", ">", "_", "|", "_",
	)
	return replacer.Replace(title)
}

func renameDownloadedFiles() {
	exts := []string{"*.srt", "*.mp4", "*.mkv"}

	var files []string
	for _, pattern := range exts {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			l.Error("扫描 " + pattern + " 时出错: " + err.Error())
			continue
		}
		files = append(files, matches...)
	}

	if len(files) == 0 {
		return
	}

	for _, oldPath := range files {
		newPath := cleanFileName(oldPath)
		if newPath == "" || newPath == oldPath {
			continue
		}
		if err := os.Rename(oldPath, newPath); err != nil {
			l.Error("重命名 " + oldPath + " 出错: " + err.Error())
		} else {
			l.Success("重命名: " + oldPath + " -> " + newPath)
		}
	}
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

func renameDownloadedCoverFiles() {
	extensions := []string{".jpg", ".jpeg", ".png", ".webp"}

	for _, ext := range extensions {
		files, err := filepath.Glob("*" + ext)
		if err != nil {
			continue
		}
		for _, file := range files {
			if strings.Contains(file, "thumbnail") {
				newName := cleanCoverFileName(file)
				if newName != file {
					if err := os.Rename(file, newName); err != nil {
						l.Error("重命名封面 " + file + " 出错: " + err.Error())
					} else {
						l.Success("重命名封面: " + file + " -> " + newName)
					}
				}
			}
		}
	}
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

func moveFiles() {
	targetDir, err := winfilepicker.SelectFolder("请选择目标文件夹")
	if err != nil {
		l.Warn("选择文件夹取消: " + err.Error())
		return
	}
	if err := MoveFiles(targetDir); err != nil {
		l.Error("移动文件出错: " + err.Error())
	} else {
		l.Success("文件移动完成！")
	}
}

func MoveFiles(dstDir string) error {
	dstDir = filepath.Clean(dstDir)

	if _, err := os.Stat(dstDir); os.IsNotExist(err) {
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return fmt.Errorf("创建目标目录失败: %w", err)
		}
	}

	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("获取当前目录失败: %w", err)
	}

	entries, err := os.ReadDir(wd)
	if err != nil {
		return fmt.Errorf("读取当前目录失败: %w", err)
	}

	targetExts := map[string]bool{
		".srt": true, ".mp4": true, ".mkv": true,
		".webp": true, ".png": true, ".jpg": true, ".jpeg": true,
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if !targetExts[ext] {
			continue
		}

		srcPath := filepath.Join(wd, name)
		dstPath := filepath.Join(dstDir, name)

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

	for range 5 {
		if err := os.Remove(src); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("无法删除源文件 %s: 仍被占用", src)
}

const listHeight = 14

var (
	titleStyle        = lipgloss.NewStyle().MarginLeft(2)
	itemStyle         = lipgloss.NewStyle().PaddingLeft(4)
	selectedItemStyle = lipgloss.NewStyle().PaddingLeft(2).Foreground(lipgloss.Color("170"))
	paginationStyle   = list.DefaultStyles().PaginationStyle.PaddingLeft(4)
	helpStyle         = list.DefaultStyles().HelpStyle.PaddingLeft(4).PaddingBottom(1)
)

type item string

func (i item) FilterValue() string { return "" }

type itemDelegate struct{}

func (d itemDelegate) Height() int                             { return 1 }
func (d itemDelegate) Spacing() int                            { return 0 }
func (d itemDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }
func (d itemDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	i, ok := listItem.(item)
	if !ok {
		return
	}
	str := fmt.Sprintf("%d. %s", index+1, i)
	fn := itemStyle.Render
	if index == m.Index() {
		fn = func(s ...string) string {
			return selectedItemStyle.Render("> " + strings.Join(s, " "))
		}
	}
	fmt.Fprint(w, fn(str))
}

type model struct {
	list     list.Model
	choice   string
	quitting bool
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch keypress := msg.String(); keypress {
		case "q", "ctrl+c":
			m.quitting = true
			return m, tea.Quit
		case "enter":
			if i, ok := m.list.SelectedItem().(item); ok {
				m.choice = string(i)
			}
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m model) View() string {
	if m.choice != "" || m.quitting {
		return ""
	}
	return "\n" + m.list.View()
}

var ErrUserAborted = errors.New("user aborted")

func Choose(title string, items []string) (string, error) {
	if len(items) == 0 {
		return "", ErrUserAborted
	}

	listItems := make([]list.Item, len(items))
	for i, v := range items {
		listItems[i] = item(v)
	}

	l := list.New(listItems, itemDelegate{}, 20, listHeight)
	l.Title = title
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.Styles.Title = titleStyle
	l.Styles.PaginationStyle = paginationStyle
	l.Styles.HelpStyle = helpStyle

	m := model{list: l}
	p := tea.NewProgram(m, tea.WithOutput(nil))
	finalModel, err := p.Run()
	if err != nil {
		return "", err
	}
	if finalModel.(model).choice == "" {
		return "", ErrUserAborted
	}
	return finalModel.(model).choice, nil
}
