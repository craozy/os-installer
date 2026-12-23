package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// panel arma el contenido del recuadro principal.
func (m Model) panel(w int) string {
	info := steps[m.step]
	desc := info.Desc
	if m.step == sDisk {
		desc = m.diskDesc()
	}
	parts := []string{sTitle.Render("› " + info.Title)}
	if desc != "" {
		parts = append(parts, sDim.Width(w).Render(desc))
	}
	parts = append(parts, "")

	switch m.step {
	case sWelcome:
		parts = append(parts, m.viewWelcome())
	case sDisk:
		parts = append(parts, m.viewDisk(w))
	case sUser:
		parts = append(parts, m.viewUser())
	case sPkgs:
		parts = append(parts, m.viewPkgs(w))
	case sConfirm:
		parts = append(parts, m.viewConfirm(w))
	case sInstall:
		parts = append(parts, m.viewInstall(w))
	default:
		parts = append(parts, m.viewList(w))
	}
	if m.msg != "" {
		parts = append(parts, "", sWarn.Width(w).Render("! "+m.msg))
	}
	return strings.Join(parts, "\n")
}

func (m Model) viewWelcome() string {
	var b strings.Builder
	for _, l := range logo {
		b.WriteString(sAccent.Render(l) + "\n")
	}
	b.WriteString("\n" + sText.Render("Vas a elegir cada parte del sistema. No se instala nada que no hayas marcado,\ny no se toca el disco hasta que confirmes al final.") + "\n\n")
	b.WriteString(sDim.Render("COMPROBACIONES") + "\n")
	check := func(ok bool, text string) {
		mark := sOK.Render("✓")
		if !ok {
			mark = sWarn.Render("✗")
		}
		b.WriteString(mark + " " + sText.Render(text) + "\n")
	}
	check(m.sys.UEFI, "Arrancó en modo UEFI")
	check(m.sys.Online, "Conectado a internet")
	var disks []string
	for _, d := range m.sys.Disks {
		extra := d.Kind()
		if d.HasWindows {
			extra = "con Windows"
		}
		disks = append(disks, fmt.Sprintf("%s (%s, %s)", strings.TrimPrefix(d.Path, "/dev/"), d.Size, extra))
	}
	check(len(disks) > 0, fmt.Sprintf("%d disco(s): %s", len(disks), strings.Join(disks, " y ")))
	check(true, "Memoria RAM: "+m.sys.RAM)
	b.WriteString(sViolet.Render("i") + " " + sText.Render("Placa de video: "+m.sys.GPU) + "\n")
	if m.opts.DryRun {
		b.WriteString(sViolet.Render("i") + " " + sText.Render("Modo de prueba: se muestran los comandos, no se ejecuta nada") + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// optionRow dibuja una opción de lista estilo "( ) / (•)".
func optionRow(w int, selected bool, label, detail, tg string, warn bool) string {
	pointer, mark, ls := "  ", sDim.Render("( )"), sText
	if selected {
		pointer, mark, ls = sAccent.Render("› "), sAccent.Render("(•)"), sBright
	}
	line1 := pointer + mark + " " + ls.Render(label)
	if t := tag(tg, warn); t != "" {
		gap := w - lipgloss.Width(line1) - lipgloss.Width(t)
		line1 += strings.Repeat(" ", max(gap, 1)) + t
	}
	row := line1
	if detail != "" {
		row += "\n      " + sDim.Render(detail)
	}
	if selected {
		return sSel.Width(w).Render(row)
	}
	return row
}

func (m Model) viewList(w int) string {
	l := m.lists[m.step]
	var rows []string
	if m.step == sTZ {
		f := sDim.Render("/ filtrar zonas")
		if l.filtering || l.filter != "" {
			f = sAccent.Render("/ ") + sBright.Render(l.filter)
			if l.filtering {
				f += sAccent.Render("▏")
			}
		}
		rows = append(rows, f, "")
	}
	win := m.windowsSurvives()
	for _, i := range l.visible() {
		it := l.items[i]
		if m.step == sBoot && it.Value == "systemd-boot" && win {
			it.Tag, it.Warn = "no ve Windows", true
		}
		rows = append(rows, optionRow(w, i == l.sel, it.Label, it.Detail, it.Tag, it.Warn))
	}
	if m.step == sBoot && win {
		rows = append(rows, "", sViolet.Render("i Se encontró Windows: con Limine, GRUB y rEFInd se agrega al menú de arranque."))
	}
	if m.step == sWM {
		rows = append(rows, "", sDim.Render("Todos son Wayland. Se suma lo mínimo: barra (waybar), lanzador (fuzzel) y notificaciones (mako)."))
	}
	return strings.Join(rows, "\n")
}

func (m Model) viewUser() string {
	labels := []string{"Nombre del equipo (hostname)", "Nombre completo", "Usuario", "Contraseña", "Repetir contraseña"}
	var b strings.Builder
	for i, ti := range m.inputs {
		l := sText.Render(labels[i])
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cBorder).Padding(0, 1).Width(36)
		if i == m.focus {
			l = sAccent.Render(labels[i])
			box = box.BorderForeground(cAccent)
		}
		b.WriteString(l + "\n" + box.Render(ti.View()) + "\n")
	}
	p1, p2 := m.inputs[3].Value(), m.inputs[4].Value()
	if p1 != "" || p2 != "" {
		if p1 == p2 {
			b.WriteString(sOK.Render("✓ las contraseñas coinciden") + "\n")
		} else {
			b.WriteString(sWarn.Render("✗ las contraseñas no coinciden") + "\n")
		}
	}
	mark := "[ ]"
	if m.sameRoot {
		mark = "[x]"
	}
	line := sAccent.Render(mark) + " Usar la misma contraseña para root"
	if m.focus == len(m.inputs) {
		line = sSel.Render(sAccent.Render("› ") + line)
	} else {
		line = "  " + line
	}
	b.WriteString(line + "\n" + sDim.Render("tab cambia de campo · espacio marca la casilla"))
	return b.String()
}

func (m Model) viewPkgs(w int) string {
	var b strings.Builder
	b.WriteString(sDim.Render("[■] Siempre: ") + sText.Render(basePkgLine) + "\n\n")

	craftMark := "[ ]"
	if m.craft {
		craftMark = "[x]"
	}
	craft := sAccent.Render(craftMark) + " " + sBright.Render("Craft Apps") + sDim.Render(" · la oficina de ArtCraft, todo en una opción") + "  " + tag("AUR", false) +
		"\n    " + sDim.Render("WordCraft (textos) · GridCraft (planillas) · PdfCraft (PDF) · DeckCraft (presentaciones)")
	if m.pkgCur == 0 {
		craft = sSel.Width(w).Render(sAccent.Render("›") + craft)
	} else {
		craft = " " + craft
	}
	b.WriteString(craft + "\n\n")

	colW := (w - 2) / 2
	var left, right []string
	half := (len(m.pkgs) + 1) / 2
	for i, p := range m.pkgs {
		mark := sDim.Render("[ ]")
		name := sText.Render(p.Label)
		if p.On {
			mark, name = sAccent.Render("[x]"), sBright.Render(p.Label)
		}
		cell := mark + " " + name
		det := sDim.Render(p.Detail)
		gap := colW - 2 - lipgloss.Width(cell) - lipgloss.Width(det)
		cell = cell + strings.Repeat(" ", max(gap, 1)) + det
		if m.pkgCur == i+1 {
			cell = sSel.Render(sAccent.Render("›") + cell)
		} else {
			cell = " " + cell
		}
		if i < half {
			left = append(left, cell)
		} else {
			right = append(right, cell)
		}
	}
	cols := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(colW+1).Render(strings.Join(left, "\n")),
		" ",
		lipgloss.NewStyle().Width(colW+1).Render(strings.Join(right, "\n")))
	b.WriteString(cols + "\n\n")

	n := 0
	for _, p := range m.pkgs {
		if p.On {
			n++
		}
	}
	if m.craft {
		n++
	}
	b.WriteString(sDim.Render("Elegidos: ") + sBright.Render(fmt.Sprint(n)) + sDim.Render(" extra · espacio para marcar · ←/→ cambia de columna"))
	return b.String()
}
