# ytd

TUI 的 YouTube 视频、字幕、封面下载工具

## 依赖

- [yt-dlp](https://github.com/yt-dlp/yt-dlp) - 视频信息获取与下载核心
- [ffmpeg](https://ffmpeg.org/) - 音视频流合并
- 操作系统：Windows

以上工具需安装在系统 PATH 中。

## 安装

从 [Releases](https://github.com/zyoung11/ytd/releases) 下载最新版 ytd.exe 即可使用。

## 功能

- 视频下载 - 自动选择最高规格的视频流和音频流，分别下载后用 ffmpeg 合并
  - 输出格式可选 mp4 或 mkv
  - mp4 按兼容性自动降级：直接复制 > 音频转 AAC > 重编码
- 纯音频下载 - 选择码率，下载后转为 MP3
- 字幕下载 - 选择语言，下载 srt 格式字幕
- 封面下载 - 选择分辨率，下载视频封面

## 使用

直接运行 ytd.exe，按终端提示操作即可。

## 协议

MIT
