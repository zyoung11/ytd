package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"

	"ytd/internal/config"
	"ytd/internal/downloader"
	"ytd/internal/fileops"
	logger "ytd/internal/log"
	"ytd/internal/tui"
	"ytd/internal/winfilepicker"
)

var l = logger.Logger{}

func main() {
	fileops.RemoveNulArtifact()

	cfg, err := config.Load()
	if err != nil {
		l.Error("读取 config.json 出错: " + err.Error())
		os.Exit(1)
	}

	dl := downloader.New(cfg.CookiesFromBrowser)

	for {
		clearScreen()
		l.Prompt("请选择要下载的内容")
		choice, err := tui.Choose("", []string{"视频", "字幕", "封面"})
		if err != nil {
			l.Warn("操作已取消")
			return
		}

		rawURL := inputURL()
		if rawURL == "" {
			continue
		}
		clearScreen()

		snapshot := fileops.Snapshot()
		var files []string
		switch choice {
		case "视频":
			files = downloadVideo(dl, rawURL, snapshot)
		case "字幕":
			files = downloadSubtitles(dl, rawURL, snapshot)
		case "封面":
			files = downloadCover(dl, rawURL, snapshot)
		}
		if len(files) > 0 {
			moveFiles(files)
		}
	}
}

// inputURL 循环读取用户输入的视频 URL，直到输入非空或输入流结束
func inputURL() string {
	reader := bufio.NewReader(os.Stdin)
	for {
		l.Input("请输入视频URL: ")
		u, err := reader.ReadString('\n')
		if err != nil {
			l.Error("读取输入出错: " + err.Error())
			return ""
		}
		u = strings.TrimSpace(u)
		if u != "" {
			return u
		}
		l.Warn("URL不能为空，请重新输入")
	}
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

// downloadVideo 执行视频下载流程，返回本次产生并整理好的文件列表，失败时返回 nil
func downloadVideo(dl *downloader.Downloader, rawURL string, snapshot map[string]bool) []string {
	info, err := dl.GetInfo(rawURL)
	if err != nil {
		l.Error("获取视频信息出错: " + err.Error())
		return nil
	}

	bestVideo := downloader.FindBestVideo(info.Formats)
	bestAudio := downloader.FindBestAudio(info.Formats)

	if bestVideo == nil && bestAudio == nil {
		l.Warn("未找到可用的流")
		return nil
	}

	l.Prompt("请选择下载类型")
	dlType, err := tui.Choose("", []string{"视频+音频", "纯音频"})
	if err != nil {
		l.Warn("操作已取消")
		return nil
	}

	if dlType == "纯音频" {
		return downloadAudioOnly(dl, rawURL, info, snapshot)
	}

	if bestVideo == nil {
		l.Warn("未找到可用的视频流")
		return nil
	}
	if bestAudio == nil {
		l.Warn("未找到可用的音频流，将仅下载视频")
	}

	videoVBR := downloader.Numeric(bestVideo.VBR)

	l.Info("已自动选择最高规格的流:")
	fmt.Println()
	l.Info(fmt.Sprintf("  视频流: ID=%s | %s | %dx%d | %dkbps | 编码=%s",
		bestVideo.FormatID, bestVideo.Ext, bestVideo.Width, bestVideo.Height, int(videoVBR), bestVideo.VCodec))
	if bestAudio != nil {
		audioABR := downloader.Numeric(bestAudio.ABR)
		l.Info(fmt.Sprintf("  音频流: ID=%s | %s | %dkbps | 编码=%s",
			bestAudio.FormatID, bestAudio.Ext, int(audioABR), bestAudio.ACodec))
	}
	fmt.Println()

	l.Prompt("是否使用以上规格进行下载？")
	confirm, err := tui.Choose("", []string{"是，继续", "否，返回主菜单"})
	if err != nil || confirm != "是，继续" {
		l.Info("已取消，返回主菜单")
		return nil
	}

	l.Prompt("请选择输出容器格式")
	container, err := tui.Choose("", []string{"mp4", "mkv"})
	if err != nil {
		l.Warn("操作已取消")
		return nil
	}

	title := fileops.SanitizeTitle(info.Title)

	videoFile := fmt.Sprintf("%s_video.%s", title, bestVideo.Ext)
	if err := dl.DownloadStream(bestVideo.FormatID, videoFile, bestVideo.Size(), rawURL); err != nil {
		l.Error("下载视频流失败: " + err.Error())
		return nil
	}

	var audioFile string
	if bestAudio != nil {
		audioFile = fmt.Sprintf("%s_audio.%s", title, bestAudio.Ext)
		if err := dl.DownloadStream(bestAudio.FormatID, audioFile, bestAudio.Size(), rawURL); err != nil {
			l.Error("下载音频流失败: " + err.Error())
			return nil
		}
	}

	outputFile := fmt.Sprintf("%s_final.%s", title, container)
	l.Info("正在使用 ffmpeg 合并流...")
	if err := downloader.Merge(videoFile, audioFile, outputFile, container); err != nil {
		l.Error("合并失败: " + err.Error())
		return nil
	}

	os.Remove(videoFile)
	if audioFile != "" {
		os.Remove(audioFile)
	}

	l.Success("视频下载完成: " + outputFile)
	return fileops.NewFiles(snapshot)
}

// downloadAudioOnly 选择音频码率后下载并转为 MP3，返回本次产生并整理好的文件列表
func downloadAudioOnly(dl *downloader.Downloader, rawURL string, info *downloader.Info, snapshot map[string]bool) []string {
	var audioInfos []struct {
		bitrate int
		label   string
	}
	seenABR := make(map[int]bool)

	for _, f := range info.Formats {
		if f.ACodec != "" && f.ACodec != "none" && (f.VCodec == "" || f.VCodec == "none") {
			abr := downloader.Numeric(f.ABR)
			if abr > 0 && !seenABR[int(abr)] {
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
		return nil
	}

	sort.Slice(audioInfos, func(i, j int) bool {
		return audioInfos[i].bitrate < audioInfos[j].bitrate
	})

	var labels []string
	for _, a := range audioInfos {
		labels = append(labels, a.label)
	}

	l.Prompt("请选择音频质量")
	selected, err := tui.Choose("", labels)
	if err != nil {
		l.Warn("操作已取消")
		return nil
	}

	var maxBitrate int
	for _, a := range audioInfos {
		if a.label == selected {
			maxBitrate = a.bitrate
			break
		}
	}

	formatFilter := fmt.Sprintf("bestaudio[abr<=%d]/bestaudio", maxBitrate)
	title := fileops.SanitizeTitle(info.Title)

	if err := dl.ExtractAudio(formatFilter, title, rawURL); err != nil {
		l.Error("下载音频出错: " + err.Error())
		return nil
	}

	l.Success("音频下载完成")
	return fileops.RenameDownloaded(fileops.NewFiles(snapshot))
}

// downloadSubtitles 选择字幕后下载 srt 文件，返回本次产生并整理好的文件列表
func downloadSubtitles(dl *downloader.Downloader, rawURL string, snapshot map[string]bool) []string {
	l.Info("正在获取视频信息...")

	info, err := dl.GetInfo(rawURL)
	if err != nil {
		l.Error("获取视频信息出错: " + err.Error())
		return nil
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
		return nil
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
	selectedName, err := tui.Choose("", displayLabels)
	if err != nil {
		l.Warn("操作已取消")
		return nil
	}

	langCode := langMap[selectedName]
	l.Info("正在下载字幕: " + langCode)

	if err := dl.DownloadSubtitles(rawURL, langCode); err != nil {
		l.Error("下载字幕出错: " + err.Error())
		return nil
	}

	l.Success("字幕下载完成")
	return fileops.RenameDownloaded(fileops.NewFiles(snapshot))
}

// downloadCover 选择封面后下载，返回本次产生并整理好的文件列表
func downloadCover(dl *downloader.Downloader, rawURL string, snapshot map[string]bool) []string {
	l.Info("正在获取封面信息...")

	info, err := dl.GetInfo(rawURL)
	if err != nil {
		l.Error("获取封面信息出错: " + err.Error())
		return nil
	}

	thumbnails := info.Thumbnails
	if len(thumbnails) == 0 {
		l.Warn("未找到可用的封面")
		return nil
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

	if len(options) == 0 {
		l.Warn("所有封面均缺少尺寸信息，将使用 yt-dlp 默认下载")
		return finishCover(dl, rawURL, info.Title, "", snapshot)
	}

	options = append(options, thumbOption{"默认 (yt-dlp 自动选择)", ""})

	var displayLabels []string
	for _, o := range options {
		displayLabels = append(displayLabels, o.label)
	}

	l.Prompt("请选择要下载的封面")
	selectedLabel, err := tui.Choose("", displayLabels)
	if err != nil {
		l.Warn("操作已取消")
		return nil
	}

	var selectedURL string
	for _, o := range options {
		if o.label == selectedLabel {
			selectedURL = o.url
			break
		}
	}

	l.Info("正在下载封面: " + selectedLabel)
	return finishCover(dl, rawURL, info.Title, selectedURL, snapshot)
}

func finishCover(dl *downloader.Downloader, rawURL, title, thumbURL string, snapshot map[string]bool) []string {
	if thumbURL == "" {
		if err := dl.DownloadCoverDefault(rawURL); err != nil {
			l.Error("下载封面出错: " + err.Error())
			return nil
		}
	} else {
		name := fileops.SanitizeTitle(title)
		if name == "" {
			name = "thumbnail"
		}
		filename := fmt.Sprintf("%s_thumb1%s", name, downloader.CoverExt(thumbURL))
		if err := downloader.DownloadCoverDirect(thumbURL, filename); err != nil {
			l.Error("下载封面出错: " + err.Error())
			return nil
		}
	}

	l.Success("封面下载完成")
	return fileops.RenameCover(fileops.NewFiles(snapshot))
}

// moveFiles 弹出文件夹选择框，将下载产物移动到目标目录
func moveFiles(files []string) {
	targetDir, err := winfilepicker.SelectFolder("请选择目标文件夹")
	if err != nil {
		l.Warn("选择文件夹取消: " + err.Error())
		return
	}
	if err := fileops.MoveTo(files, targetDir); err != nil {
		l.Error("移动文件出错: " + err.Error())
		return
	}
	l.Success("文件移动完成！")
}
