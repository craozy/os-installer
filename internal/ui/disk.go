package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/sysinfo"
)

const minDualFree = 20 << 30 // 20 GB

var modeNames = []string{"Automático", "Junto a Windows", "Manual"}
var modeDetails = []string{"borra un disco entero", "usa el espacio libre", "elegís cada partición"}

// initialManual carga las particiones que ya existen, todas sin tocar.
func initialManual(sys sysinfo.Info) []config.Partition {
	var parts []config.Partition
	for _, d := range sys.Disks {
		for _, p := range d.Parts {
			fs := p.FS
			if fs == "" {
				fs = "—"
			}
			parts = append(parts, config.Partition{
				Path: p.Path, Disk: d.Path, Size: p.Size, FS: fs, Windows: p.IsWindows, Bytes: p.SizeBytes,
			})
		}
	}
	return parts
}

func (m Model) diskDesc() string {
	switch m.mode {
	case config.ModeDual:
		return m.T("Instala CachyOS en el espacio libre del disco de Windows. Al prender la PC elegís cuál usar.")
	case config.ModeManual:
		return m.T("Asigná dónde se monta cada partición y con qué formato.")
	default:
		return m.T("Se usa el disco entero. Lo que tenga adentro se borra.")
	}
}

// windowsSurvives dice si después de instalar sigue habiendo un Windows para el menú.
func (m Model) windowsSurvives() bool {
	switch m.mode {
	case config.ModeDual:
		return true
	case config.ModeManual:
		for _, p := range m.manual {
			if p.Windows && p.FS == "fat32" && !p.Format {
				return true
			}
		}
		return false
	default:
		for i, d := range m.sys.Disks {
			if d.HasWindows && i != m.autoDisk {
				return true
			}
		}
		return false
	}
}

func (m Model) diskError() string {
	if len(m.sys.Disks) == 0 {
		return m.T("No se encontró ningún disco.")
	}
	switch m.mode {
	case config.ModeDual:
		d := m.sys.Disks[m.dualDisk]
		if !d.HasWindows {
			return m.T("Ningún disco tiene Windows: usá Automático o Manual.")
		}
		if d.FreeBytes < minDualFree {
			return m.F("Hay %s libres y hacen falta al menos 20 GB. Achicá Windows desde \"Administración de discos\".",
				sysinfo.HumanSize(d.FreeBytes))
		}
	case config.ModeManual:
		if errs := config.ManualErrors(m.manual, m.lang); len(errs) > 0 {
			return errs[0]
		}
	}
	return ""
}

func (m Model) diskKey(key string) Model {
	m.msg = ""
	switch key {
	case "tab":
		m.mode = (m.mode + 1) % 3
		return m
	case "shift+tab":
		m.mode = (m.mode + 2) % 3
		return m
	}
	n := len(m.sys.Disks)
	switch m.mode {
	case config.ModeAuto, config.ModeDual:
		cur := &m.autoDisk
		if m.mode == config.ModeDual {
			cur = &m.dualDisk
		}
		switch key {
		case "up", "k":
			if n > 0 {
				*cur = (*cur + n - 1) % n
			}
		case "down", "j":
			if n > 0 {
				*cur = (*cur + 1) % n
			}
		case "left", "h":
			m.fs.move(-1)
		case "right", "l":
			m.fs.move(1)
		}
	case config.ModeManual:
		m = m.manualKey(key)
	}
	return m
}

// mrow es una fila de la tabla manual: una partición (part >= 0) o el
// espacio libre de un disco (part = -1).
type mrow struct {
	disk string
	part int
}

// manualRows arma las filas: por cada disco, sus particiones y al final su espacio libre.
func (m Model) manualRows() []mrow {
	var rows []mrow
	for _, d := range m.sys.Disks {
		for i, p := range m.manual {
			if p.Disk == d.Path {
				rows = append(rows, mrow{d.Path, i})
			}
		}
		rows = append(rows, mrow{d.Path, -1})
	}
	return rows
}

// freeBytes es lo que queda libre en un disco después de las particiones nuevas.
// Si hay una nueva que usa "el resto", el libre queda en 0.
func (m Model) freeBytes(disk string) int64 {
	d, ok := m.sys.Disk(disk)
	if !ok {
		return 0
	}
	free := m.baseFree(disk, d.FreeBytes)
	for _, p := range m.manual {
		if p.Disk != disk || !p.New {
			continue
		}
		if p.SizeGB == 0 {
			return 0
		}
		free -= int64(p.SizeGB) << 30
	}
	return max(free, 0)
}

// restBytes es el tamaño de la partición nueva que usa "el resto" de un disco.
func (m Model) restBytes(disk string) int64 {
	d, _ := m.sys.Disk(disk)
	free := m.baseFree(disk, d.FreeBytes)
	for _, p := range m.manual {
		if p.Disk == disk && p.New && p.SizeGB > 0 {
			free -= int64(p.SizeGB) << 30
		}
	}
	return max(free, 0)
}

// baseFree es el libre del disco más lo que dejan las particiones marcadas para borrar.
func (m Model) baseFree(disk string, free int64) int64 {
	for _, p := range m.manual {
		if p.Disk == disk && p.Delete {
			free += p.Bytes
		}
	}
	return free
}

// sizeKey maneja el campo donde se escribe el tamaño en GB.
func (m Model) sizeKey(k tea.KeyMsg) (Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		m.sizeEdit = false
		return m, nil
	case "enter":
		m.manual = append([]config.Partition(nil), m.manual...)
		p := &m.manual[m.sizePart]
		v := strings.TrimSpace(m.sizeInput.Value())
		if v == "" || v == "0" {
			p.SizeGB, p.Size = 0, sizeLabel(0)
			m.sizeEdit = false
			return m, nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			m.msg = m.T("Escribí un número de GB, por ejemplo 50 (vacío = todo el resto).")
			return m, nil
		}
		avail := m.restBytes(p.Disk) + int64(p.SizeGB)<<30
		if int64(n)<<30 > avail {
			m.msg = m.F("En %s quedan %s libres.", p.Disk, sysinfo.HumanSize(avail))
			return m, nil
		}
		p.SizeGB, p.Size = n, sizeLabel(n)
		m.sizeEdit, m.msg = false, ""
		return m, nil
	}
	if k.Type == tea.KeyRunes {
		for _, r := range k.Runes {
			if r < '0' || r > '9' {
				return m, nil // solo números
			}
		}
	}
	var cmd tea.Cmd
	m.sizeInput, cmd = m.sizeInput.Update(k)
	return m, cmd
}

func (m Model) manualKey(key string) Model {
	if len(key) == 1 {
		key = strings.ToLower(key) // que funcione también con mayúsculas
	}
	m.manual = append([]config.Partition(nil), m.manual...)
	rows := m.manualRows()
	if len(rows) == 0 {
		return m
	}
	if m.manualCur >= len(rows) {
		m.manualCur = len(rows) - 1
	}
	r := rows[m.manualCur]
	switch key {
	case "up", "k":
		m.manualCur = (m.manualCur + len(rows) - 1) % len(rows)
		return m
	case "down", "j":
		m.manualCur = (m.manualCur + 1) % len(rows)
		return m
	case "n":
		if m.freeBytes(r.disk) < 1<<30 {
			m.msg = m.F("No queda espacio libre en %s.", r.disk)
			return m
		}
		// La nueva va al final de las particiones de ese disco.
		at := len(m.manual)
		for i, p := range m.manual {
			if p.Disk == r.disk {
				at = i + 1
			}
		}
		np := newPart(m.manual, r.disk)
		m.manual = append(m.manual[:at], append([]config.Partition{np}, m.manual[at:]...)...)
		for i, row := range m.manualRows() {
			if row.part == at {
				m.manualCur = i
			}
		}
		return m
	}
	if r.part < 0 {
		if strings.Contains("fmxsd ", key) {
			m.msg = m.T("Esta fila es el espacio libre: tocá n para crear una partición acá.")
		}
		return m
	}
	p := &m.manual[r.part]
	if p.Delete && key != "d" && strings.Contains("fmxs ", key) {
		m.msg = m.T("Esta partición se va a borrar: tocá d para conservarla.")
		return m
	}
	switch key {
	case "f":
		p.FS = cycle(fsCycle, p.FS)
	case "m":
		p.Mount = cycle(mountCycle, p.Mount)
		if p.Mount == "swap" {
			p.FS = "swap"
		}
	case "x", " ":
		if p.New {
			m.msg = m.T("Una partición nueva siempre se formatea.")
		} else {
			p.Format = !p.Format
		}
	case "s":
		if p.New {
			m.sizeEdit, m.sizePart = true, r.part
			m.sizeInput.SetValue("")
			if p.SizeGB > 0 {
				m.sizeInput.SetValue(strconv.Itoa(p.SizeGB))
			}
			m.sizeInput.CursorEnd()
			m.sizeInput.Focus()
		} else {
			m.msg = m.T("Solo se puede cambiar el tamaño de las particiones nuevas.")
		}
	case "d":
		switch {
		case p.New:
			m.manual = append(m.manual[:r.part], m.manual[r.part+1:]...)
		case p.Windows:
			m.msg = m.T("Las particiones de Windows no se borran desde el instalador.")
		default:
			p.Delete = !p.Delete
			if p.Delete {
				p.Mount, p.Format = "", false
			}
		}
	}
	return m
}

func cycle(list []string, v string) string {
	for i, x := range list {
		if x == v {
			return list[(i+1)%len(list)]
		}
	}
	return list[0]
}

func sizeLabel(gb int) string {
	if gb == 0 {
		return "resto libre"
	}
	return fmt.Sprintf("%d GB", gb)
}

// newPart propone una partición nueva: primero /boot (1 GB), después / (resto).
func newPart(parts []config.Partition, disk string) config.Partition {
	hasBoot, hasRoot := false, false
	for _, p := range parts {
		hasBoot = hasBoot || p.Mount == "/boot"
		hasRoot = hasRoot || p.Mount == "/"
	}
	switch {
	case !hasBoot:
		return config.Partition{Disk: disk, FS: "fat32", Mount: "/boot", Format: true, New: true, SizeGB: 1, Size: "1 GB"}
	case !hasRoot:
		return config.Partition{Disk: disk, FS: "btrfs", Mount: "/", Format: true, New: true, Size: "resto libre"}
	default:
		return config.Partition{Disk: disk, FS: "ext4", Format: true, New: true, Size: "resto libre"}
	}
}

func (m Model) viewDisk(w, h int) string {
	var b strings.Builder
	var pills []string
	for i, name := range modeNames {
		if config.DiskMode(i) == m.mode {
			pills = append(pills, sBadge.Render(m.T(name)))
		} else {
			pills = append(pills, sChip.Render(m.T(name)))
		}
	}
	b.WriteString(strings.Join(pills, " ") + "  " + sDim.Render(m.T(modeDetails[m.mode])+m.T(" · tab cambia de modo")) + "\n\n")

	switch m.mode {
	case config.ModeManual:
		b.WriteString(m.viewManual(w, h-2)) // -2: las fichas de modo y la línea en blanco
	case config.ModeDual:
		b.WriteString(m.viewDual(w))
	default:
		b.WriteString(m.viewAuto(w))
	}
	return b.String()
}

func (m Model) diskTag(d sysinfo.Disk) (string, bool) {
	switch {
	case d.HasWindows:
		return m.T("tiene Windows"), true
	case len(d.Parts) > 0:
		return m.T("tiene datos"), true
	default:
		return m.T("vacío"), false
	}
}

func (m Model) fsRow(w int) string {
	var row []string
	for i, it := range m.fs.items {
		if i == m.fs.sel {
			row = append(row, sAccent.Render("(•) ")+sBright.Render(it.Label))
		} else {
			row = append(row, sDim.Render("( ) "+it.Label))
		}
	}
	return sDim.Render(m.T("Formato de / (←/→):  ")) + strings.Join(row, "  ") + "\n" +
		sDim.Width(w).Render(m.fs.items[m.fs.sel].Label+": "+m.T(m.fs.items[m.fs.sel].Detail))
}

func (m Model) viewAuto(w int) string {
	var rows []string
	for i, d := range m.sys.Disks {
		t, warn := m.diskTag(d)
		rows = append(rows, optionBlock(w, i == m.autoDisk, d.Path, t, warn, sDim.Render(fmt.Sprintf("%s · %s · %s", d.Model, d.Size, d.Kind()))))
	}
	rows = append(rows, "", m.fsRow(w))
	if len(m.sys.Disks) > 0 {
		d := m.sys.Disks[m.autoDisk]
		root := sysinfo.HumanSize(d.SizeBytes - 1<<30)
		rows = append(rows, "", sDim.Render(m.F("Así va a quedar %s:", d.Path)),
			lipgloss.NewStyle().Background(lipgloss.Color("#2a2340")).Foreground(lipgloss.Color("#d4c9ff")).Render(" EFI · 1 GB · fat32 ")+
				lipgloss.NewStyle().Background(cAccent).Foreground(cDark).Bold(true).Width(max(w-22, 20)).
					Render(m.F(" / (raíz) · %s · %s", root, m.fs.value())),
			sDim.Render(m.T("swap: zram (usa la RAM, no ocupa una partición)")))
	}
	return strings.Join(rows, "\n")
}

func (m Model) viewDual(w int) string {
	var rows []string
	for i, d := range m.sys.Disks {
		t, warn := m.diskTag(d)
		label := m.F("%s · %s · %s libres", d.Path, d.Size, sysinfo.HumanSize(d.FreeBytes))
		rows = append(rows, optionBlock(w, i == m.dualDisk, label, t, warn && !d.HasWindows))
	}
	if len(m.sys.Disks) > 0 {
		d := m.sys.Disks[m.dualDisk]
		rows = append(rows, "")
		for _, p := range d.Parts {
			label := p.FS
			if p.Label != "" {
				label += " · " + p.Label
			}
			rows = append(rows, sDim.Render(fmt.Sprintf("  %-16s %-8s %s", strings.TrimPrefix(p.Path, "/dev/"), p.Size, label))+"  "+sViolet.Render(m.T("no se toca")))
		}
		free := d.FreeBytes - 1<<30
		rows = append(rows, sAccent.Render(fmt.Sprintf("  %-16s %-8s %s", m.T("espacio libre"), sysinfo.HumanSize(d.FreeBytes), "→ CachyOS")),
			sText.Render(m.F("Se crea en el espacio libre: EFI 1 GB + / (raíz) %s · %s", sysinfo.HumanSize(max(free, 0)), m.fs.value())),
			sViolet.Render(m.T("i ¿No hay espacio libre? Achicá Windows antes desde \"Administración de discos\".")),
			sWarn.Render(m.T("! Si Windows usa BitLocker, tené a mano la clave de recuperación.")),
			sViolet.Render(m.T("i Desactivá el \"Inicio rápido\" de Windows para no dañar sus archivos.")),
			m.fsRow(w))
	}
	return strings.Join(rows, "\n")
}

func (m Model) viewManual(w, h int) string {
	// Se arman las líneas de la tabla por separado para poder hacer scroll.
	// cur es la línea del cursor y curTitle, la del título de su disco.
	var lines []string
	cur, curTitle := 0, 0
	add := func(s string, _ int) { lines = append(lines, s) }
	header := sDim.Render(fmt.Sprintf("  %-16s %-13s %-7s %-7s %s", m.T("PARTICIÓN"), m.T("TAMAÑO"), m.T("FORMATO"), m.T("MONTAR"), m.T("FORMATEAR")))
	lastDisk := ""
	t := 0
	for i, r := range m.manualRows() {
		if r.disk != lastDisk {
			if lastDisk != "" {
				add("", t)
			}
			if d, ok := m.sys.Disk(r.disk); ok {
				t = len(lines)
				add(sBright.Render(d.Path)+sDim.Render(fmt.Sprintf(" · %s · %s ", d.Model, d.Size))+tag(d.Kind(), false), t)
				add(m.diskBar(r.disk, w), t)
			}
			add(header, t)
			lastDisk = r.disk
		}
		selected := i == m.manualCur
		if selected {
			cur, curTitle = len(lines), t
		}
		if r.part < 0 {
			free := m.freeBytes(r.disk)
			line := fmt.Sprintf("%-16s %-13s", m.T("espacio libre"), sysinfo.HumanSize(free))
			hint := m.T("← n crea una partición")
			if free < 1<<30 {
				hint = m.T("(sin espacio libre)")
			}
			if selected {
				add(sSel.Width(w).Render(sAccent.Render("› ")+sBright.Render(line)+" "+sDim.Render(hint)), t)
			} else {
				add("  "+sAccent.Render(line)+" "+sDim.Render(hint), t)
			}
			continue
		}
		p := m.manual[r.part]
		name := strings.TrimPrefix(p.Path, "/dev/")
		size := p.Size
		if p.New {
			name = m.T("(nueva)")
			if p.SizeGB == 0 {
				size = sysinfo.HumanSize(m.restBytes(r.disk)) + m.T(" resto")
			}
		}
		mount := p.Mount
		if mount == "" {
			mount = "—"
		}
		fmtTxt := "[ ]"
		if p.Format {
			fmtTxt = "[x]"
		}
		if p.Windows {
			name += " (Win)"
		}
		fs := p.FS
		if p.Delete {
			fs, mount, fmtTxt = "—", "—", m.T("se borra")
		}
		if m.sizeEdit && r.part == m.sizePart {
			size = m.sizeInput.View() + " GB"
		}
		line := fmt.Sprintf("%-16s %-13s %-7s %-7s %s", name, size, fs, mount, fmtTxt)
		if selected {
			line = sSel.Width(w).Render(sAccent.Render("› ") + sBright.Render(line))
		} else {
			style := sText
			switch {
			case (p.Windows && p.Format) || p.Delete:
				style = sWarn
			case p.Windows:
				style = sViolet
			case p.New:
				style = sAccent
			}
			line = "  " + style.Render(line)
		}
		add(line, t)
	}

	errs := config.ManualErrors(m.manual, m.lang)
	var checks []string
	for _, e := range errs {
		checks = append(checks, sWarn.Render("✗ "+e))
	}
	if len(errs) == 0 {
		checks = append(checks, sOK.Render(m.T("✓ / y /boot asignados")))
	}
	if m.windowsSurvives() {
		checks = append(checks, sViolet.Render(m.T("i Windows detectado: se agrega al menú de arranque")))
	}
	// Las verificaciones quedan siempre a la vista; la tabla usa el resto.
	room := h - len(checks) - 1
	table := strings.Join(windowLines(lines, cur, curTitle, room, w, m.T("más")), "\n")
	return table + "\n\n" + strings.Join(checks, "\n")
}

// windowLines recorta la tabla a room líneas, con el cursor a la vista. Si el
// título del disco del cursor quedó arriba, se repite al principio, y avisa
// cuántas líneas quedan arriba y abajo.
func windowLines(lines []string, cur, curTitle, room, w int, moreWord string) []string {
	if len(lines) <= room || room <= 0 {
		return lines
	}
	more := func(n int, arrow string) string {
		return sDim.Width(w).Render(fmt.Sprintf("  %s %d %s", arrow, n, moreWord))
	}
	// Primero: que la ventana empiece en el título del disco del cursor.
	from := curTitle
	size := room - 1 // la línea de "↓ más"
	if from > 0 {
		size-- // la de "↑ más"
	}
	if cur >= from+size {
		// No entra desde el título: se centra el cursor y se repite el título arriba.
		size = max(room-3, 1)
		from = max(min(cur-size/2, len(lines)-size), curTitle+1)
	}
	to := min(from+size, len(lines))
	var out []string
	if from > 0 {
		out = append(out, more(from, "↑"))
	}
	if from > curTitle {
		out = append(out, lines[curTitle])
	}
	out = append(out, lines[from:to]...)
	if to < len(lines) {
		out = append(out, more(len(lines)-to, "↓"))
	}
	return out
}

// diskBar dibuja cómo queda repartido el disco: Windows en azul, la raíz de
// CachyOS en rosa, otras particiones nuevas o montadas en rosa apagado, lo que
// no se toca en gris y el espacio libre punteado.
func (m Model) diskBar(disk string, w int) string {
	d, ok := m.sys.Disk(disk)
	if !ok || d.SizeBytes <= 0 {
		return ""
	}
	type seg struct {
		bytes int64
		col   lipgloss.Color
	}
	var segs []seg
	for _, p := range m.manual {
		if p.Disk != disk || p.Delete {
			continue
		}
		b := p.Bytes
		if p.New {
			b = int64(p.SizeGB) << 30
			if p.SizeGB == 0 {
				b = m.restBytes(disk)
			}
		}
		col := cBorder
		switch {
		case p.Windows:
			col = cWinBlue
		case p.Mount == "/":
			col = cAccent
		case p.New || p.Mount != "":
			col = cAccent2
		}
		segs = append(segs, seg{b, col})
	}
	var out strings.Builder
	used := 0
	for _, sg := range segs {
		n := int(float64(sg.bytes) / float64(d.SizeBytes) * float64(w))
		if sg.bytes > 0 && n == 0 {
			n = 1 // que se vea aunque sea chiquita
		}
		n = min(n, w-used)
		out.WriteString(lipgloss.NewStyle().Foreground(sg.col).Render(strings.Repeat("█", n)))
		used += n
	}
	out.WriteString(lipgloss.NewStyle().Foreground(cLine).Render(strings.Repeat("░", max(w-used, 0))))
	return out.String()
}
