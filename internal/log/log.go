package logger

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
)

// Logger 按 log-format 规范输出终端日志，前缀与颜色基于 Catppuccin Macchiato
type Logger struct{}

var (
	promptStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8aadf4"))
	inputStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#8aadf4"))
	infoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#8aadf4"))
	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6da95"))
	warnStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#eed49f"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ed8796"))
)

func (Logger) Prompt(msg string) {
	fmt.Println(promptStyle.Render("[?] " + msg))
}

func (Logger) Input(msg string) {
	fmt.Print(inputStyle.Render("[>] " + msg))
}

func (Logger) Info(msg string) {
	fmt.Println(infoStyle.Render("[i] " + msg))
}

func (Logger) Success(msg string) {
	fmt.Println(successStyle.Render("[+] " + msg))
}

func (Logger) Warn(msg string) {
	fmt.Println(warnStyle.Render("[!] " + msg))
}

func (Logger) Error(msg string) {
	fmt.Println(errorStyle.Render("[-] " + msg))
}
