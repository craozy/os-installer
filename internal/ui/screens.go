package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/lang"
)

// panel arma el contenido de la tarjeta: título, descripción y la pantalla.
// h es el alto disponible, para que las listas largas hagan scroll.
func (m Model) panel(w, h int) string {
	if m.step == sWelcome {
		return m.viewWelcome(w)
	}
	info := steps[m.step]
	desc := m.T(info.Desc)
	if m.step == sDisk {
		desc = m.diskDesc()
	}
	if m.step == sPkgs {
		desc = m.F("Prendé las fichas que vas a usar. Siempre van: %s.", basePkgLine)
	}
	head := []string{sTitle.Render(m.T(info.Title))}
	if desc != "" {
		head = append(head, sDim.Width(w).Render(desc))
	}
	head = append(head, "")
	var foot []string
	if m.msg != "" {
		foot = append(foot, "", sWarn.Width(w).Render("! "+m.msg))
	}
	room := h - lipgloss.Height(strings.Join(head, "\n")) - len(foot)

	var body string
	switch m.step {
	case sDisk:
		body = m.viewDisk(w, room)
	case sWM:
		body = m.viewWM(w)
	case sUser:
		body = m.viewUser(w)
	case sPkgs:
		body = m.viewPkgs(w)
	case sConfirm:
		body = m.viewConfirm(w)
	case sInstall:
		body = m.viewInstall(w, room)
	default:
		body = m.viewList(w, room)
	}
	return strings.Join(append(append(head, body), foot...), "\n")
}

func (m Model) viewWelcome(w int) string {
	var b []string
	for _, l := range logo {
		b = append(b, sAccent.Render(l))
	}
	logoBlock := center(w, lipgloss.JoinVertical(lipgloss.Left, b...))
	text := lipgloss.NewStyle().Width(min(w, 66)).Align(lipgloss.Center).Foreground(cDim).
		Render(m.T("Vas a elegir cada parte del sistema. No se instala nada que no hayas marcado, y el disco no se toca hasta que confirmes al final."))

	// Idioma del instalador: se cambia con ←/→.
	langs := []struct {
		l    lang.Lang
		name string
	}{{lang.EN, "English"}, {lang.ES, "Español"}}
	var pills []string
	for _, x := range langs {
		if x.l == m.lang {
			pills = append(pills, sBadge.Render(x.name))
		} else {
			pills = append(pills, sChip.Render(x.name))
		}
	}
	selector := center(w, strings.Join(pills, " ")+sDim.Render("  ←→"))

	var checks []string
	check := func(ok bool, text string) {
		mark := sOK.Render("✓")
		if !ok {
			mark = sWarn.Render("✗")
		}
		checks = append(checks, mark+" "+sText.Render(text))
	}
	info := func(text string) { checks = append(checks, sViolet.Render("i")+" "+sText.Render(text)) }
	check(m.sys.UEFI, m.T("Arrancó en modo UEFI"))
	check(m.sys.Online, m.T("Conectado a internet"))
	var disks []string
	for _, d := range m.sys.Disks {
		name := strings.TrimPrefix(d.Path, "/dev/")
		if d.HasWindows {
			name += m.T(" (con Windows)")
		}
		disks = append(disks, name)
	}
	check(len(disks) > 0, m.F("Discos: %s", strings.Join(disks, m.T(" y "))))
	check(true, m.F("Memoria RAM: %s", m.sys.RAM))
	info(m.F("Video: %s", m.gpuName()))
	if m.opts.DryRun {
		info(m.T("Modo de prueba: no se ejecuta nada"))
	} else {
		info(m.T("El pendrive de la ISO queda oculto"))
	}
	cellW := (w - 2) / 2
	cell := lipgloss.NewStyle().Width(cellW).Background(cRowBg).Padding(0, 1).MaxHeight(1)
	var rows []string
	for i := 0; i < len(checks); i += 2 {
		l, r := cell.Render(checks[i]), ""
		if i+1 < len(checks) {
			r = cell.Render(checks[i+1])
		}
		rows = append(rows, l+"  "+r)
	}
	return strings.Join([]string{selector, "", logoBlock, "", center(w, sTitle.Render(m.T("Instalemos CachyOS, a tu manera"))),
		center(w, text), "", strings.Join(rows, "\n")}, "\n")
}

// gpuName es la placa de video detectada, o "no detectada".
func (m Model) gpuName() string {
	if m.sys.GPU == "" {
		return m.T("no detectada")
	}
	return m.sys.GPU
}

// optionBlock dibuja una opción: ● nombre ··· etiqueta, y abajo sus detalles.
// La elegida va con fondo rosa oscuro.
func optionBlock(w int, selected bool, label, tg string, warn bool, details ...string) string {
	bg, mark, ls := cRowBg, sFaint.Render("○"), sText
	if selected {
		bg, mark, ls = cSelBg, sAccent.Render("●"), sBright
	}
	row := lipgloss.NewStyle().Background(bg).Width(w).Padding(0, 1)
	line1 := mark + " " + ls.Render(label)
	if t := tag(tg, warn); t != "" {
		gap := w - 2 - lipgloss.Width(line1) - lipgloss.Width(t)
		line1 += strings.Repeat(" ", max(gap, 1)) + t
	}
	lines := []string{row.Render(line1)}
	for _, d := range details {
		if d != "" {
			lines = append(lines, row.Render("  "+d))
		}
	}
	return strings.Join(lines, "\n")
}

// scroll muestra los bloques que entran en h líneas, siempre con el elegido a
// la vista, y avisa cuántos quedan arriba o abajo.
func scroll(blocks []string, sel, h, w int, gap bool, more string) string {
	sep := ""
	if gap {
		sep = "\n"
	}
	all := strings.Join(blocks, "\n"+sep)
	if lipgloss.Height(all) <= h || len(blocks) == 0 {
		return all
	}
	from, to := sel, sel+1 // ventana [from, to)
	size := func(a, b int) int { return lipgloss.Height(strings.Join(blocks[a:b], "\n")) + 2 }
	for {
		grew := false
		if to < len(blocks) && size(from, to+1) <= h {
			to, grew = to+1, true
		}
		if from > 0 && size(from-1, to) <= h {
			from, grew = from-1, true
		}
		if !grew {
			break
		}
	}
	moreLine := func(n int, arrow string) string {
		if n == 0 {
			return ""
		}
		return sDim.Width(w).Render(fmt.Sprintf("  %s %d %s", arrow, n, more))
	}
	return moreLine(from, "↑") + "\n" + strings.Join(blocks[from:to], "\n") + "\n" + moreLine(len(blocks)-to, "↓")
}

// localePreview muestra cómo se ven fechas y números con cada idioma.
var localePreview = map[string]string{
	"es_AR.UTF-8": "martes 24 de diciembre · 1.234,56",
	"es_ES.UTF-8": "martes, 24 de diciembre · 1.234,56",
	"es_MX.UTF-8": "martes, 24 de diciembre · 1,234.56",
	"en_US.UTF-8": "Tuesday, December 24 · 1,234.56",
	"pt_BR.UTF-8": "terça-feira, 24 de dezembro · 1.234,56",
}

func (m Model) viewList(w, h int) string {
	l := m.lists[m.step]
	var top, bottom []string
	if m.step == sTZ {
		f := sDim.Render(m.T("/ filtrar zonas"))
		if l.filtering || l.filter != "" {
			f = sAccent.Bold(true).Render("/ ") + sBright.Render(l.filter)
			if l.filtering {
				f += sAccent.Render("▏")
			}
		}
		count := sDim.Render(m.F("%d de %d", len(l.visible()), len(l.items)))
		border := cLine
		if l.filtering {
			border = cAccent
		}
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Padding(0, 1)
		top = append(top, box.Render(spread(w-4, f, "", count)))
	}
	if m.step == sGPU {
		top = append(top, sOK.Render("✓ ")+sBright.Render(m.F("Detecté: %s", m.gpuName()))+
			sDim.Render(m.T(" · con Automático, chwd elige el driver")), "")
	}
	win := m.windowsSurvives()
	if m.step == sLang {
		bottom = append(bottom, "", sDim.Render(m.T("así se ve  "))+sText.Render(localePreview[l.value()]))
	}
	if m.step == sBoot && win {
		bottom = append(bottom, "", sViolet.Render(m.T("i Se encontró Windows: con Limine, GRUB y rEFInd se agrega al menú de arranque.")))
	}
	if m.step == sKernel {
		bottom = append(bottom, "", sDim.Render(m.T("Podés sumar otro kernel después con pacman y elegirlo al arrancar.")))
	}

	wmLabel := m.lists[sWM].items[m.lists[sWM].sel].Label
	var blocks []string
	selPos := 0
	for pos, i := range l.visible() {
		it := l.items[i]
		if m.step == sBoot && it.Value == "systemd-boot" && win {
			it.Tag, it.Warn = m.T("no ve Windows"), true
		}
		sel := i == l.sel
		if m.step == sShell {
			sel = it.Value == m.shellValue()
			if !m.shellOK(i) {
				blocks = append(blocks, lipgloss.NewStyle().Width(w).Padding(0, 1).Render(
					sFaint.Render("○ "+m.T(it.Label))+"  "+tag(m.F("no anda con %s", wmLabel), true)+"\n  "+sFaint.Render(m.T(it.Detail))))
				continue
			}
			blocks = append(blocks, optionBlock(w, sel, m.T(it.Label), m.T(it.Tag), it.Warn, sDim.Render(m.T(it.Detail)),
				sOK.Render(m.F("✓ funciona con %s", wmLabel))))
		} else {
			blocks = append(blocks, optionBlock(w, sel, m.T(it.Label), m.T(it.Tag), it.Warn, sDim.Render(m.T(it.Detail))))
		}
		if sel {
			selPos = pos
		}
	}
	fixed := lipgloss.Height(strings.Join(append(append([]string{}, top...), bottom...), "\n"))
	if len(top) == 0 && len(bottom) == 0 {
		fixed = 0
	}
	room := h - fixed
	gap := lipgloss.Height(strings.Join(blocks, "\n"))+len(blocks)-1 <= room
	list := scroll(blocks, selPos, room, w, gap, m.T("más"))
	return strings.Join(append(append(top, list), bottom...), "\n")
}

// viewWM muestra los entornos como tarjetas 2×2 con un dibujito del mosaico.
func (m Model) viewWM(w int) string {
	l := m.lists[sWM]
	cardW := (w - 2) / 2
	var cards []string
	for i, it := range l.items {
		on := i == l.sel
		border, mark, ls := cBorder, sFaint.Render("○"), sText
		if on {
			border, mark, ls = cAccent, sAccent.Render("●"), sBright
		}
		pw := cardW - 4
		title := mark + " " + ls.Render(it.Label)
		title += strings.Repeat(" ", max(pw-lipgloss.Width(title)-lipgloss.Width(tag(it.Tag, false)), 1)) + tag(it.Tag, false)
		body := strings.Join([]string{tilePreview(it.Value, pw, on), title, sDim.Width(pw).Render(m.T(it.Detail))}, "\n")
		cards = append(cards, lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
			Padding(0, 1).Width(cardW-2).Render(body))
	}
	var rows []string
	for i := 0; i < len(cards); i += 2 {
		row := cards[i]
		if i+1 < len(cards) {
			row = lipgloss.JoinHorizontal(lipgloss.Top, cards[i], "  ", cards[i+1])
		}
		rows = append(rows, row)
	}
	note := sDim.Width(w).Render(m.T("Todos son Wayland. Sin shell se suma lo mínimo: waybar (barra), fuzzel (lanzador) y mako (avisos)."))
	return strings.Join(rows, "\n") + "\n" + note
}

// tilePreview dibuja con bloques cómo acomoda las ventanas cada entorno.
func tilePreview(wm string, w int, on bool) string {
	a, b, c := lipgloss.Color("#4a5163"), lipgloss.Color("#2f3546"), lipgloss.Color("#383f51")
	if on {
		a, b, c = cAccent, cAccent2, lipgloss.Color("#5e3150")
	}
	blk := func(col lipgloss.Color, n int) string {
		return lipgloss.NewStyle().Foreground(col).Render(strings.Repeat("█", max(n, 1)))
	}
	big := w * 3 / 5
	rest := w - big - 1
	lines := make([]string, 4)
	for y := range lines {
		switch wm {
		case "niri": // columnas que siguen hacia la derecha
			q := (w - 4) / 4
			lines[y] = blk(b, q) + " " + blk(a, q+q/2) + " " + blk(c, q+q/2) + " " + sFaint.Render(strings.Repeat("┆", 1))
		case "mangowc": // maestro a la izquierda y una pila de ventanas finas
			col := b
			if y%2 == 1 {
				col = c
			}
			lines[y] = blk(a, w/2) + " " + blk(col, w-w/2-1)
		case "sway": // pestañas arriba, una ventana grande abajo
			if y == 0 {
				t := (w - 2) / 3
				lines[y] = blk(a, t) + " " + blk(b, t) + " " + blk(b, w-2*t-2)
			} else {
				lines[y] = blk(c, w)
			}
		default: // hyprland: una grande y dos apiladas
			col := b
			if y >= 2 {
				col = c
			}
			lines[y] = blk(a, big) + " " + blk(col, rest)
		}
	}
	return strings.Join(lines, "\n")
}

// userFields es el orden en pantalla (y del tab) de los campos de m.inputs.
var userFields = []int{1, 2, 3, 4, 0}

var userLabels = []string{"Nombre del equipo", "Nombre completo", "Usuario", "Contraseña", "Repetir contraseña"}

func (m Model) viewUser(w int) string {
	colW := (w - 3) / 2
	field := func(pos int) string {
		i := userFields[pos]
		focused := m.focus == pos
		label, line := sDim.Render(m.T(userLabels[i])), lipgloss.NewStyle().Foreground(cBorder)
		if focused {
			label, line = sAccent.Render(m.T(userLabels[i])), line.Foreground(cAccent)
		}
		value := lipgloss.NewStyle().Width(colW).MaxHeight(1).Render(" " + m.inputs[i].View())
		help := ""
		switch i {
		case 2:
			help = sDim.Render(m.T("minúsculas, sin espacios"))
		case 0:
			help = sDim.Render(m.T("así se ve en la red"))
		case 4:
			p1, p2 := m.inputs[3].Value(), m.inputs[4].Value()
			switch {
			case p2 == "":
			case p1 == p2:
				help = sOK.Render(m.T("✓ coinciden"))
			default:
				help = sWarn.Render(m.T("✗ no coinciden"))
			}
		}
		return lipgloss.NewStyle().Width(colW).Render(label + "\n" + value + "\n" + line.Render(strings.Repeat("━", colW)) + "\n" + help)
	}
	mark := sFaint.Render("[ ]")
	if m.sameRoot {
		mark = sAccent.Render("[x]")
	}
	root := mark + " " + sText.Render(m.T("Misma contraseña para root"))
	if m.focus == len(userFields) {
		root = sSel.Render(sAccent.Render("› ") + root)
	} else {
		root = "  " + root
	}
	row := func(a, b string) string { return lipgloss.JoinHorizontal(lipgloss.Top, a, "   ", b) }
	return strings.Join([]string{
		row(field(0), field(1)),
		row(field(2), field(3)),
		row(field(4), lipgloss.NewStyle().Width(colW).Render("\n"+root)),
	}, "\n")
}

// pkgCats es el orden de las categorías; se leen de a dos por fila.
var pkgCats = []string{"Terminales", "Shells", "Navegadores", "Explorador de archivos", "Desarrollo",
	"Sistema", "Oficina", "Multimedia", "Juegos", "IA"}

var catShort = map[string]string{"Explorador de archivos": "Explorador"}

func (m Model) viewPkgs(w int) string {
	colW := (w - 3) / 2
	labelW := 12
	chipsW := colW - labelW
	cur := -1
	if order := m.pkgOrder(); m.pkgCur < len(order) {
		cur = order[m.pkgCur]
	}
	cell := func(cat string, items []int) string {
		var lines []string
		line := ""
		for _, i := range items {
			c := m.pkgChip(i, i == cur)
			if line != "" && lipgloss.Width(line)+1+lipgloss.Width(c) > chipsW {
				lines = append(lines, line)
				line = ""
			}
			if line != "" {
				line += " "
			}
			line += c
		}
		lines = append(lines, line)
		name := cat
		if s, ok := catShort[cat]; ok {
			name = s
		}
		label := lipgloss.NewStyle().Width(labelW).Foreground(cDim).Render(m.T(name))
		return lipgloss.NewStyle().Width(colW).Render(lipgloss.JoinHorizontal(lipgloss.Top, label, strings.Join(lines, "\n")))
	}
	var rows []string
	sep := lipgloss.NewStyle().Foreground(lipgloss.Color("#1d222d")).Render(strings.Repeat("─", w))
	for _, r := range m.pkgRows() {
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, cell(r.cats[0], r.items[0]), "   ", cell(r.cats[1], r.items[1])), sep)
	}
	detail := ""
	if cur >= 0 {
		p := m.pkgs[cur]
		detail = sBright.Render(p.Label)
		if p.Tag != "" {
			detail += " " + tag(p.Tag, false)
		}
		switch {
		case p.ID == engramID && !m.anyAgent():
			detail += sWarn.Render(m.T("  necesita un agente de IA: prendé Claude Code, OpenCode o Codex"))
		case p.Sub != "":
			detail += sDim.Render("  " + m.T(p.Sub))
		}
	}
	return strings.Join(rows[:len(rows)-1], "\n") + "\n\n" + detail
}

// pkgChip es una ficha: prendida en rosa, apagada en gris. La del cursor
// lleva una flechita.
func (m Model) pkgChip(i int, cursor bool) string {
	p := m.pkgs[i]
	label := p.Label
	if p.Tag == "AUR" {
		label += " ·aur"
	}
	st := lipgloss.NewStyle().Padding(0, 1).Background(cChipBg).Foreground(lipgloss.Color("#c3c9d6"))
	switch {
	case p.ID == engramID && !m.anyAgent():
		st = st.Background(lipgloss.Color("#161a22")).Foreground(cFaint)
	case p.On:
		st = st.Background(cAccent).Foreground(cDark).Bold(true)
	}
	if cursor {
		st = st.Underline(true)
		return sBright.Render("›") + st.Render(label)
	}
	return " " + st.Render(label)
}
