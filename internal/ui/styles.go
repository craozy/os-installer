package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/lang"
)

const (
	cAccent  = lipgloss.Color("#ff79c6") // rosa chicle
	cAccent2 = lipgloss.Color("#7a3d64") // rosa apagado (ventanas de fondo, partes secundarias)
	cViolet  = lipgloss.Color("#b4a0ff")
	cWarn    = lipgloss.Color("#ff9b7a")
	cOK      = lipgloss.Color("#7ee787")
	cDim     = lipgloss.Color("#8b93a7")
	cFaint   = lipgloss.Color("#5c6478")
	cText    = lipgloss.Color("#d6dbe6")
	cBright  = lipgloss.Color("#eef1f7")
	cBorder  = lipgloss.Color("#3a4152")
	cLine    = lipgloss.Color("#2a3140")
	cRowBg   = lipgloss.Color("#171b24") // fondo de una opción
	cSelBg   = lipgloss.Color("#2a1d2b") // fondo de la opción elegida (rosa oscuro)
	cChipBg  = lipgloss.Color("#232836")
	cDark    = lipgloss.Color("#0b0d12")
	cWinBlue = lipgloss.Color("#3d4f7a")
)

var (
	sText   = lipgloss.NewStyle().Foreground(cText)
	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sFaint  = lipgloss.NewStyle().Foreground(cFaint)
	sBright = lipgloss.NewStyle().Foreground(cBright).Bold(true)
	sAccent = lipgloss.NewStyle().Foreground(cAccent)
	sViolet = lipgloss.NewStyle().Foreground(cViolet)
	sWarn   = lipgloss.NewStyle().Foreground(cWarn)
	sOK     = lipgloss.NewStyle().Foreground(cOK)
	sTitle  = lipgloss.NewStyle().Foreground(cBright).Bold(true)
	sBadge  = lipgloss.NewStyle().Background(cAccent).Foreground(cDark).Bold(true).Padding(0, 1)
	sSel    = lipgloss.NewStyle().Background(cSelBg)
	sChip   = lipgloss.NewStyle().Background(cChipBg).Foreground(cDim).Padding(0, 1)

	sCard = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cLine)
)

// tag es una etiqueta corta tipo ficha: "sugerido" en rosa, el resto en violeta
// y las advertencias en naranja.
func tag(text string, warn bool) string {
	if text == "" {
		return ""
	}
	st := lipgloss.NewStyle().Foreground(cViolet).Background(lipgloss.Color("#262236")).Padding(0, 1)
	switch {
	case warn:
		st = st.Foreground(cWarn).Background(lipgloss.Color("#3a2420"))
	case text == "sugerido" || text == lang.EN.T("sugerido"):
		st = st.Foreground(cAccent).Background(lipgloss.Color("#3a2236"))
	}
	return st.Render(text)
}

// center centra cada línea de s en un ancho w.
func center(w int, s string) string {
	return lipgloss.PlaceHorizontal(w, lipgloss.Center, s)
}

// spread pone left a la izquierda, right a la derecha y mid en el medio.
func spread(w int, left, mid, right string) string {
	free := w - lipgloss.Width(left) - lipgloss.Width(right)
	if mid == "" || lipgloss.Width(mid)+2 > free {
		return left + strings.Repeat(" ", max(free, 1)) + right
	}
	l := (free - lipgloss.Width(mid)) / 2
	return left + strings.Repeat(" ", l) + mid + strings.Repeat(" ", free-l-lipgloss.Width(mid)) + right
}
