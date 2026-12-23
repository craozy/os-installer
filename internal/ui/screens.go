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
		if m.step == sShell && !m.shellOK(i) {
			rows = append(rows, sDim.Faint(true).Render("  ( ) "+it.Label)+"  "+tag("no anda con "+m.lists[sWM].items[m.lists[sWM].sel].Label, true)+
				"\n      "+sDim.Faint(true).Render(it.Detail))
			continue
		}
		sel := i == l.sel
		if m.step == sShell {
			sel = it.Value == m.shellValue()
		}
		rows = append(rows, optionRow(w, sel, it.Label, it.Detail, it.Tag, it.Warn))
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

	colW := (w - 2) / len(pkgColumns)
	cur := -1
	if order := m.pkgOrder(); m.pkgCur < len(order) {
		cur = order[m.pkgCur]
	}
	var cols []string
	for c, cats := range pkgColumns {
		var lines []string
		for _, cat := range cats {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, sAccent.Render(strings.ToUpper(cat)))
			for _, i := range m.pkgLayout()[c] {
				p := m.pkgs[i]
				if p.Cat != cat {
					continue
				}
				mark, name := sDim.Render("[ ]"), sText.Render(p.Label)
				disabled := p.ID == engramID && !m.anyAgent()
				switch {
				case disabled:
					mark, name = sDim.Faint(true).Render("[ ]"), sDim.Faint(true).Render(p.Label)
				case p.On:
					mark, name = sAccent.Render("[x]"), sBright.Render(p.Label)
				}
				cell := mark + " " + name
				if t := tag(p.Tag, false); t != "" && !disabled {
					cell += " " + t
				}
				if disabled {
					cell += " " + sDim.Faint(true).Render("(elegí un agente)")
				}
				if i == cur {
					cell = sSel.Render(sAccent.Render("›") + cell)
				} else {
					cell = " " + cell
				}
				lines = append(lines, cell)
				if p.Sub != "" {
					lines = append(lines, sDim.PaddingLeft(5).Width(colW-1).Render(p.Sub))
				}
			}
		}
		cols = append(cols, lipgloss.NewStyle().Width(colW).Render(strings.Join(lines, "\n")))
	}
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cols...) + "\n\n")

	n := 0
	for _, p := range m.pkgs {
		if p.On {
			n++
		}
	}
	b.WriteString(sDim.Render("Elegidos: ") + sBright.Render(fmt.Sprint(n)) + sDim.Render(" · espacio marca · ←/→ cambia de columna"))
	return b.String()
}
