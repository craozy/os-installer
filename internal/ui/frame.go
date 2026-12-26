package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/config"
)

// El diseño "asistente centrado": arriba el avance (14 rayitas), en el medio
// una tarjeta con la pantalla actual y sus botones, y abajo los atajos.

// cardWidth es el ancho preferido de la tarjeta en cada pantalla.
func (m Model) cardWidth() int {
	switch m.step {
	case sWelcome:
		return 96
	case sShell, sUser:
		return 86
	case sDisk, sInstall, sPkgs:
		return 104
	case sWM, sConfirm:
		return 94
	default:
		return 80
	}
}

// layout calcula cuánto mide cada parte según el tamaño de la terminal.
type layout struct {
	w, h     int
	roomy    bool // hay lugar para líneas en blanco de aire
	cardW    int
	innerW   int // ancho útil adentro de la tarjeta
	contentH int // alto útil para el contenido de la pantalla
}

func (m Model) layout() layout {
	w, h := max(m.width, 80), max(m.height, 24)
	l := layout{w: w, h: h, roomy: h >= 34}
	l.cardW = min(w-2, m.cardWidth())
	padX := 3
	if l.cardW < 84 {
		padX = 2
	}
	l.innerW = l.cardW - 2 - 2*padX
	top, bottom, frame := 3, 1, 2 // encabezado+avance, atajos, borde de la tarjeta
	if l.roomy {
		top, bottom, frame = 5, 2, 4 // con líneas en blanco y relleno vertical
	}
	nav := 0
	if n := m.nav(l.innerW); n != "" {
		nav = lipgloss.Height(n) + 1 // + el separador
	}
	l.contentH = h - top - bottom - frame - nav
	return l
}

// View dibuja la pantalla completa.
func (m Model) View() string {
	l := m.layout()

	left := sAccent.Bold(true).Render("◆ os-installer")
	right := sDim.Render(m.version() + " · " + m.T("ctrl+c salir"))
	if m.step == sInstall && !m.done {
		right = sDim.Render(m.version() + " · " + m.T("no apagues la máquina"))
	}
	header := spread(l.w, left, "", right)

	var segs []string
	for i := stepID(0); i < numSteps; i++ {
		c := cLine
		if i <= m.step {
			c = cAccent
		}
		segs = append(segs, lipgloss.NewStyle().Foreground(c).Render("━━━"))
	}
	progress := center(l.w, strings.Join(segs, " "))
	where := center(l.w, sDim.Render(m.T("paso "))+sBright.Render(fmt.Sprint(int(m.step)+1))+
		sDim.Render(m.F(" de %d · %s", int(numSteps), m.T(steps[m.step].Label))))

	content := lipgloss.NewStyle().Width(l.innerW).MaxHeight(max(l.contentH, 1)).Render(m.panel(l.innerW, l.contentH))
	inner := content
	if nav := m.nav(l.innerW); nav != "" {
		inner += "\n" + lipgloss.NewStyle().Foreground(cLine).Render(strings.Repeat("─", l.innerW)) + "\n" + nav
	}
	padY, padX := 0, (l.cardW-2-l.innerW)/2
	if l.roomy {
		padY = 1
	}
	card := center(l.w, sCard.Padding(padY, padX).Render(inner))

	parts := []string{header}
	if l.roomy {
		parts = append(parts, "")
	}
	parts = append(parts, progress, where)
	if l.roomy {
		parts = append(parts, "")
	}
	parts = append(parts, card)
	used := lipgloss.Height(strings.Join(parts, "\n"))
	if gap := l.h - used - 1; gap > 0 {
		parts = append(parts, strings.Repeat("\n", gap-1))
	}
	parts = append(parts, center(l.w, m.chips()))
	return strings.Join(parts, "\n")
}

func (m Model) version() string {
	if m.opts.Version == "" {
		return "dev"
	}
	return m.opts.Version
}

// nav es la fila de botones al pie de la tarjeta: Atrás, una ayuda y Siguiente.
func (m Model) nav(w int) string {
	enterBtn := func(label string) string {
		return sBadge.Render(label) + sDim.Render(" enter")
	}
	switch m.step {
	case sWelcome:
		return center(w, enterBtn(m.T("Empezar →")))
	case sInstall:
		if !m.done {
			return ""
		}
		return spread(w, "", sDim.Render(m.F("el detalle está en %s", m.opts.LogPath)), enterBtn(m.T("Salir")))
	}
	back := sDim.Render("esc") + sText.Render(m.T(" ← Atrás"))
	next := enterBtn(m.T("Siguiente →"))
	if m.step == sConfirm {
		next = enterBtn(m.T("Instalar ahora"))
	}
	hint := sDim.Render(m.hint())
	if lipgloss.Width(back)+lipgloss.Width(hint)+lipgloss.Width(next)+4 > w {
		// La ayuda no entra entre los botones: va en su propio renglón.
		return center(w, hint) + "\n" + spread(w, back, "", next)
	}
	return spread(w, back, hint, next)
}

// hint es la ayuda de teclas de cada pantalla, en el medio de los botones.
func (m Model) hint() string {
	switch m.step {
	case sTZ:
		return m.T("/ filtrar · ↑↓ elegir")
	case sDisk:
		if m.mode == config.ModeManual {
			if m.sizeEdit {
				return m.T("tamaño en GB + enter · vacío = el resto · esc cancela")
			}
			return m.T("n nueva · d borrar · f formato · m montar · x formatear · s tamaño")
		}
		return m.T("tab modo · ↑↓ disco · ←→ formato")
	case sWM:
		return m.T("←→↑↓ elegir")
	case sUser:
		return m.T("tab cambia de campo · espacio marca")
	case sPkgs:
		return m.F("%d elegidos · espacio prende/apaga", m.pkgCount())
	case sConfirm:
		return m.T("esc para cambiar algo")
	}
	return m.T("↑↓ elegir")
}

// chips son los atajos generales, abajo de todo.
func (m Model) chips() string {
	keys := []string{m.T("↑↓ mover"), m.T("espacio marcar"), m.T("enter seguir"), m.T("esc volver")}
	if m.step == sWelcome {
		keys = []string{m.T("←→ idioma"), m.T("enter empezar")}
	}
	if m.step == sInstall {
		keys = []string{m.F("el log completo queda en %s", m.opts.LogPath)}
	}
	var out []string
	for _, k := range keys {
		out = append(out, sChip.Render(k))
	}
	return strings.Join(out, " ")
}

func (m Model) pkgCount() int {
	n := 0
	for _, p := range m.pkgs {
		if p.On && !(p.ID == engramID && !m.anyAgent()) {
			n++
		}
	}
	return n
}
