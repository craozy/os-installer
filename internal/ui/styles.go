package ui

import "github.com/charmbracelet/lipgloss"

const (
	cAccent = lipgloss.Color("#ff79c6") // rosa chicle
	cViolet = lipgloss.Color("#b4a0ff")
	cWarn   = lipgloss.Color("#ff9b7a")
	cOK     = lipgloss.Color("#7ee787")
	cDim    = lipgloss.Color("#8b93a7")
	cText   = lipgloss.Color("#d6dbe6")
	cBright = lipgloss.Color("#eef1f7")
	cBorder = lipgloss.Color("#3a4152")
	cSelBg  = lipgloss.Color("#1c2230")
	cDark   = lipgloss.Color("#0b0d12")
)

var (
	sText   = lipgloss.NewStyle().Foreground(cText)
	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sBright = lipgloss.NewStyle().Foreground(cBright).Bold(true)
	sAccent = lipgloss.NewStyle().Foreground(cAccent)
	sViolet = lipgloss.NewStyle().Foreground(cViolet)
	sWarn   = lipgloss.NewStyle().Foreground(cWarn)
	sOK     = lipgloss.NewStyle().Foreground(cOK)
	sTitle  = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sBadge  = lipgloss.NewStyle().Background(cAccent).Foreground(cDark).Bold(true).Padding(0, 1)
	sSel    = lipgloss.NewStyle().Background(cSelBg)
	sKey    = lipgloss.NewStyle().Foreground(cDim).Border(lipgloss.NormalBorder(), false, false, false, false)

	sSidebar = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cBorder).Padding(0, 1)
	sPanel   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Padding(1, 2)
)

func tag(text string, warn bool) string {
	if text == "" {
		return ""
	}
	if warn {
		return sWarn.Render("[" + text + "]")
	}
	return sViolet.Render("[" + text + "]")
}
