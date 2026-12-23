package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/sysinfo"
)

const minDualFree = 20 << 30 // 20 GB

var modeNames = []string{"Automático", "Junto a Windows", "Manual"}
var modeDetails = []string{"borra un disco entero", "usa el espacio libre, Windows no se toca", "elegís qué va en cada partición"}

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
				Path: p.Path, Disk: d.Path, Size: p.Size, FS: fs, Windows: p.IsWindows,
			})
		}
	}
	return parts
}

func (m Model) diskDesc() string {
	switch m.mode {
	case config.ModeDual:
		return "Instala CachyOS en el espacio libre del disco de Windows. Al prender la PC elegís cuál usar."
	case config.ModeManual:
		return "Asigná dónde se monta cada partición y con qué formato."
	default:
		return "Se usa el disco entero. Lo que tenga adentro se borra."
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
		return "No se encontró ningún disco."
	}
	switch m.mode {
	case config.ModeDual:
		d := m.sys.Disks[m.dualDisk]
		if !d.HasWindows {
			return "Ningún disco tiene Windows: usá Automático o Manual."
		}
		if d.FreeBytes < minDualFree {
			return fmt.Sprintf("Hay %s libres y hacen falta al menos 20 GB. Achicá Windows desde \"Administración de discos\".",
				sysinfo.HumanSize(d.FreeBytes))
		}
	case config.ModeManual:
		if errs := config.ManualErrors(m.manual); len(errs) > 0 {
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
		m.manual = append([]config.Partition(nil), m.manual...)
		total := len(m.manual)
		if total == 0 {
			if key == "n" && n > 0 {
				m.manual = append(m.manual, newPart(m.manual, m.sys.Disks[0].Path))
			}
			return m
		}
		p := &m.manual[m.manualCur]
		switch key {
		case "up", "k":
			m.manualCur = (m.manualCur + total - 1) % total
		case "down", "j":
			m.manualCur = (m.manualCur + 1) % total
		case "f":
			p.FS = cycle(fsCycle, p.FS)
		case "m":
			p.Mount = cycle(mountCycle, p.Mount)
			if p.Mount == "swap" {
				p.FS = "swap"
			}
		case "x", " ":
			if !p.New {
				p.Format = !p.Format
			}
		case "s":
			if p.New {
				p.SizeGB = cycleInt(sizeCycle, p.SizeGB)
				p.Size = sizeLabel(p.SizeGB)
			}
		case "n":
			m.manual = insertAfter(m.manual, m.manualCur, newPart(m.manual, p.Disk))
			m.manualCur++
		case "d":
			if p.New {
				m.manual = append(m.manual[:m.manualCur], m.manual[m.manualCur+1:]...)
				if m.manualCur >= len(m.manual) {
					m.manualCur = max(len(m.manual)-1, 0)
				}
			} else {
				m.msg = "Solo se pueden borrar las particiones nuevas. Las que ya existen se conservan."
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

func cycleInt(list []int, v int) int {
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

func insertAfter(list []config.Partition, i int, p config.Partition) []config.Partition {
	out := append([]config.Partition(nil), list[:i+1]...)
	out = append(out, p)
	return append(out, list[i+1:]...)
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

func (m Model) viewDisk(w int) string {
	var b strings.Builder
	var cards []string
	cardW := (w - 4) / 3
	for i, name := range modeNames {
		mark, ls, border := sDim.Render("( )"), sText, cBorder
		if config.DiskMode(i) == m.mode {
			mark, ls, border = sAccent.Render("(•)"), sBright, cAccent
		}
		card := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Width(cardW-2).Padding(0, 1).
			Render(mark + " " + ls.Render(name) + "\n" + sDim.Render(modeDetails[i]))
		cards = append(cards, card)
	}
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cards[0], " ", cards[1], " ", cards[2]) + "\n")
	b.WriteString(sDim.Render("tab cambia de modo") + "\n\n")

	switch m.mode {
	case config.ModeManual:
		b.WriteString(m.viewManual(w))
	case config.ModeDual:
		b.WriteString(m.viewDual(w))
	default:
		b.WriteString(m.viewAuto(w))
	}
	return b.String()
}

func diskTag(d sysinfo.Disk) (string, bool) {
	switch {
	case d.HasWindows:
		return "tiene Windows", true
	case len(d.Parts) > 0:
		return "tiene datos", true
	default:
		return "vacío", false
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
	return sDim.Render("Sistema de archivos para / (←/→):") + "\n" + strings.Join(row, "   ") + "\n" +
		sDim.Width(w).Render(m.fs.items[m.fs.sel].Label+": "+m.fs.items[m.fs.sel].Detail)
}

func (m Model) viewAuto(w int) string {
	var rows []string
	for i, d := range m.sys.Disks {
		t, warn := diskTag(d)
		rows = append(rows, optionRow(w, i == m.autoDisk, d.Path, fmt.Sprintf("%s · %s · %s", d.Model, d.Size, d.Kind()), t, warn))
	}
	rows = append(rows, "", m.fsRow(w))
	if len(m.sys.Disks) > 0 {
		d := m.sys.Disks[m.autoDisk]
		root := sysinfo.HumanSize(d.SizeBytes - 1<<30)
		rows = append(rows, "", sDim.Render("Así va a quedar "+d.Path+":"),
			lipgloss.NewStyle().Background(lipgloss.Color("#2a2340")).Foreground(lipgloss.Color("#d4c9ff")).Render(" EFI · 1 GB · fat32 ")+
				lipgloss.NewStyle().Background(lipgloss.Color("#123a36")).Foreground(lipgloss.Color("#a6f3e5")).Width(max(w-22, 20)).
					Render(" / (raíz) · "+root+" · "+m.fs.value()),
			sDim.Render("swap: zram (usa la RAM, no ocupa una partición)"))
	}
	return strings.Join(rows, "\n")
}

func (m Model) viewDual(w int) string {
	var rows []string
	for i, d := range m.sys.Disks {
		t, warn := diskTag(d)
		detail := fmt.Sprintf("%s · %s · %s libres", d.Model, d.Size, sysinfo.HumanSize(d.FreeBytes))
		rows = append(rows, optionRow(w, i == m.dualDisk, d.Path, detail, t, warn && !d.HasWindows))
	}
	if len(m.sys.Disks) > 0 {
		d := m.sys.Disks[m.dualDisk]
		rows = append(rows, "")
		for _, p := range d.Parts {
			label := p.FS
			if p.Label != "" {
				label += " · " + p.Label
			}
			rows = append(rows, sDim.Render(fmt.Sprintf("  %-16s %-8s %s", strings.TrimPrefix(p.Path, "/dev/"), p.Size, label))+"  "+sViolet.Render("no se toca"))
		}
		free := d.FreeBytes - 1<<30
		rows = append(rows, sAccent.Render(fmt.Sprintf("  %-16s %-8s %s", "espacio libre", sysinfo.HumanSize(d.FreeBytes), "→ CachyOS")),
			"",
			sText.Render(fmt.Sprintf("Se crea en el espacio libre: EFI 1 GB + / (raíz) %s · %s", sysinfo.HumanSize(max(free, 0)), m.fs.value())),
			sViolet.Render("i ¿No hay espacio libre? Achicá Windows antes desde \"Administración de discos\"."),
			sWarn.Render("! Si Windows usa BitLocker, tené a mano la clave de recuperación."),
			sViolet.Render("i Desactivá el \"Inicio rápido\" de Windows para no dañar sus archivos."),
			"", m.fsRow(w))
	}
	return strings.Join(rows, "\n")
}

func (m Model) viewManual(w int) string {
	var b strings.Builder
	header := sDim.Render(fmt.Sprintf("  %-18s %-12s %-8s %-10s %s", "PARTICIÓN", "TAMAÑO", "FORMATO", "MONTAR EN", "FORMATEAR"))
	lastDisk := ""
	for i, p := range m.manual {
		if p.Disk != lastDisk {
			if d, ok := m.sys.Disk(p.Disk); ok {
				b.WriteString(sBright.Render(d.Path) + sDim.Render(fmt.Sprintf(" · %s · %s ", d.Model, d.Size)) + tag(d.Kind(), false) + "\n")
			}
			b.WriteString(header + "\n")
			lastDisk = p.Disk
		}
		name := strings.TrimPrefix(p.Path, "/dev/")
		if p.New {
			name = "(nueva)"
		}
		mount := p.Mount
		if mount == "" {
			mount = "—"
		}
		fmtTxt := "[ ] conservar"
		if p.Format {
			fmtTxt = "[x] sí"
		}
		line := fmt.Sprintf("%-18s %-12s %-8s %-10s %s", name, p.Size, p.FS, mount, fmtTxt)
		if p.Windows {
			line += "  " + sViolet.Render("Windows")
		}
		if i == m.manualCur {
			line = sSel.Width(w).Render(sAccent.Render("› ") + sBright.Render(line))
		} else {
			style := sText
			if p.Windows && p.Format {
				style = sWarn
			}
			line = "  " + style.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	errs := config.ManualErrors(m.manual)
	var checks []string
	for _, e := range errs {
		checks = append(checks, sWarn.Render("✗ "+e))
	}
	if len(errs) == 0 {
		checks = append(checks, sOK.Render("✓ / y /boot asignados"))
	}
	if m.windowsSurvives() {
		checks = append(checks, sViolet.Render("i Windows detectado: se agrega al menú de arranque"))
	}
	b.WriteString(strings.Join(checks, "\n") + "\n")
	b.WriteString(sDim.Render("n nueva · d borrar nueva · f formato · m montar en · x formatear · s tamaño"))
	return b.String()
}
