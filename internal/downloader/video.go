package downloader

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/schollz/progressbar/v3"
)

// DownloadStream 将指定格式流下载到文件，并显示进度条
func (d *Downloader) DownloadStream(formatID, outputFile string, fileSize int64, rawURL string) error {
	ytDlp, err := ytDlpPath()
	if err != nil {
		return err
	}

	bar := progressbar.DefaultBytes(fileSize, "  "+formatID)
	defer bar.Close()

	args := d.ytDlpArgs(rawURL, "-f", formatID, "-o", "-", "--no-progress")
	cmd := exec.Command(ytDlp, args...)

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

// Merge 使用 ffmpeg 合并视频流与音频流，mp4 按兼容性自动降级，mkv 直接复制
func Merge(videoFile, audioFile, outputFile, container string) error {
	ffmpeg, err := ffmpegPath()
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
		out, err := exec.Command(ffmpeg, buildArgs("copy", "copy")...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("ffmpeg 合并失败 (mkv): %w\n输出: %s", err, string(out))
		}
		return nil
	}

	try := func(desc string, args []string) bool {
		if err := exec.Command(ffmpeg, args...).Run(); err == nil {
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

// ExtractAudio 按格式过滤器下载音频并转为 MP3，输出名为 outputBase.mp3
func (d *Downloader) ExtractAudio(formatFilter, outputBase, rawURL string) error {
	ytDlp, err := ytDlpPath()
	if err != nil {
		return err
	}

	args := d.ytDlpArgs(rawURL,
		"-f", formatFilter,
		"--extract-audio",
		"--audio-format", "mp3",
		"--audio-quality", "0",
		"-o", outputBase+".%(ext)s",
	)

	l.Info("正在下载音频...")
	out, err := exec.Command(ytDlp, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n命令输出: %s", err, string(out))
	}
	return nil
}
