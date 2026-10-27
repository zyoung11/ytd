package downloader

import (
	"fmt"
	"os/exec"
)

// DownloadSubtitles 下载指定语言字幕并转为 srt 格式，B 站字幕源已是 srt
func (d *Downloader) DownloadSubtitles(rawURL, langs string) error {
	ytDlp, err := ytDlpPath()
	if err != nil {
		return err
	}

	args := d.ytDlpArgs(rawURL,
		"--sub-langs", langs,
		"--write-subs",
		"--write-auto-subs",
		"--sub-format", "srt/best",
		"--convert-subs", "srt",
		"--skip-download",
	)

	out, err := exec.Command(ytDlp, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n命令输出: %s", err, string(out))
	}
	return nil
}
