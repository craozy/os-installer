package ui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/plan"
	"github.com/craozy/os-installer/internal/runner"
)

type eventMsg runner.Event

func (m Model) viewConfirm(w int) string {
	c := m.Config()
	label := func(l *choice) string { return l.items[l.sel].Label }
	disk := ""
	fs := c.RootFS
	switch c.Mode {
	case config.ModeAuto:
		d := m.sys.Disks[m.autoDisk]
		disk = d.Path + " · " + d.Size + " (se borra entero)"
	case config.ModeDual:
		d := m.sys.Disks[m.dualDisk]
		disk = "Junto a Windows: " + d.Path + " · espacio libre (Windows no se toca)"
	case config.ModeManual:
		var used []string
		fss := map[string]bool{}
		for _, p := range c.Parts {
			if p.Mount != "" {
				name := strings.TrimPrefix(p.Path, "/dev/")
				if p.New {
					name = "nueva en " + strings.TrimPrefix(p.Disk, "/dev/")
				}
				used = append(used, name+" → "+p.Mount)
				fss[p.FS] = true
			}
		}
		disk = "Manual: " + strings.Join(used, ", ")
		var list []string
		for f := range fss {
			list = append(list, f)
		}
		fs = "por partición: " + strings.Join(list, ", ")
	}
	extras := 0
	for _, p := range m.pkgs {
		if p.On && p.ID != craftID {
			extras++
		}
	}
	pk := fmt.Sprintf("%d elegidos", extras)
	if m.craftOn() {
		pk += " + Craft Apps (AUR)"
	}
	rows := [][2]string{
		{"Idioma", label(m.lists[sLang]) + " (" + c.Locale + ")"},
		{"Teclado", label(m.lists[sKeymap]) + " (" + c.Keymap + ")"},
		{"Zona horaria", c.Timezone},
		{"Disco", disk},
		{"Sistema de archivos", fs},
		{"Gestor de arranque", label(m.lists[sBoot])},
		{"Kernel", c.Kernel},
		{"Drivers de video", label(m.lists[sGPU])},
		{"Entorno", label(m.lists[sWM]) + " (Wayland)"},
		{"Shell del escritorio", shellLabel(c.DesktopShell)},
		{"Usuario", c.User + " @ " + c.Hostname},
		{"Paquetes extra", pk},
	}
	var b strings.Builder
	sep := lipgloss.NewStyle().Foreground(lipgloss.Color("#1d222d")).Render(strings.Repeat("─", w))
	for i, r := range rows {
		if i > 0 && i%4 == 0 {
			b.WriteString(sep + "\n")
		}
		b.WriteString(sDim.Render(fmt.Sprintf("%-22s", r[0])) + sBright.Render(r[1]) + "\n")
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#5a2e2e")).
		Padding(0, 1).Width(w - 2)
	b.WriteString("\n" + box.Render(sWarn.Bold(true).Render("! ")+sWarn.Render(m.warnText())))
	if m.opts.DryRun {
		b.WriteString("\n" + sViolet.Render("i Modo de prueba: al instalar solo se muestran los comandos."))
	}
	return b.String()
}

func (m Model) warnText() string {
	switch m.mode {
	case config.ModeDual:
		return "Solo se usa el espacio libre de " + m.sys.Disks[m.dualDisk].Path +
			": las particiones de Windows no se tocan. Igual, hacé una copia de seguridad antes."
	case config.ModeManual:
		var names, dels []string
		for _, p := range m.manual {
			if p.Delete {
				dels = append(dels, strings.TrimPrefix(p.Path, "/dev/"))
			}
			if p.Format {
				n := strings.TrimPrefix(p.Path, "/dev/")
				if p.New {
					n = "nueva (" + p.Mount + ")"
				}
				names = append(names, n)
			}
		}
		text := ""
		if len(dels) > 0 {
			text = "Se van a BORRAR: " + strings.Join(dels, ", ") + ". "
		}
		if len(names) == 0 {
			return text + "No se formatea ninguna partición."
		}
		return text + "Se van a FORMATEAR: " + strings.Join(names, ", ") + ". Lo que tengan adentro se borra."
	default:
		d := m.sys.Disks[m.autoDisk]
		return "Se van a BORRAR todos los datos de " + d.Path + " (" + d.Size + "). Esto no se puede deshacer."
	}
}

// startInstall arma el plan y lo ejecuta en segundo plano.
func (m Model) startInstall() (tea.Model, tea.Cmd) {
	steps := plan.Build(m.Config(), m.sys)
	m.step = sInstall
	m.total = len(steps)
	m.started = time.Now()
	m.titles = nil
	for _, st := range steps {
		m.titles = append(m.titles, st.Title)
	}

	var logw io.Writer = m.opts.Log
	if logw == nil {
		f, err := os.Create(m.opts.LogPath)
		if err != nil {
			logw = io.Discard
		} else {
			logw = f
		}
	}

	raw := make(chan runner.Event)
	m.events = make(chan runner.Event, 64)
	dry := m.opts.DryRun
	go func() {
		runner.Run(context.Background(), steps, dry, logw, raw)
		close(raw)
	}()
	go func() {
		for e := range raw {
			if dry && e.Line == "" {
				time.Sleep(250 * time.Millisecond) // en modo prueba, para que se vea el avance
			}
			m.events <- e
		}
		close(m.events)
	}()
	return m, waitEvent(m.events)
}

func waitEvent(ch chan runner.Event) tea.Cmd {
	return func() tea.Msg {
		e, ok := <-ch
		if !ok {
			return nil
		}
		return eventMsg(e)
	}
}

func (m Model) onEvent(e runner.Event) (tea.Model, tea.Cmd) {
	m.curStep, m.total, m.curTitle = e.Step, e.Total, e.Title
	if e.Line != "" {
		m.lines = append(m.lines, e.Line)
		if len(m.lines) > 8 {
			m.lines = m.lines[len(m.lines)-8:]
		}
	}
	if e.Done {
		m.done, m.err, m.warnings, m.elapsed = true, e.Err, e.Warnings, e.Elapsed
		return m, nil
	}
	return m, waitEvent(m.events)
}

func (m Model) viewInstall(w, h int) string {
	pct := 0.0
	if m.total > 0 {
		pct = float64(m.curStep-1) / float64(m.total)
		if m.done && m.err == nil {
			pct = 1
		}
	}
	var b []string
	title := sBright.Render(m.curTitle)
	switch {
	case m.done && m.err != nil:
		title = sWarn.Bold(true).Render("✗ Falló el paso: " + m.curTitle)
	case m.done:
		title = sOK.Bold(true).Render("✓ Instalación terminada") + sDim.Render(" · tardó "+m.elapsed.Round(time.Second).String())
	default:
		title = m.spin.View() + " " + title
	}
	pct = min(max(pct, 0), 1)
	b = append(b, spread(w, title, "", sAccent.Bold(true).Render(fmt.Sprintf("%.0f%%", pct*100))))
	b = append(b, progressBar(w, pct))
	elapsed := ""
	if !m.started.IsZero() && !m.done {
		elapsed = fmt.Sprintf(" · lleva %d min", int(time.Since(m.started).Minutes()))
	}
	b = append(b, sDim.Render(fmt.Sprintf("paso %d de %d", m.curStep, m.total)+elapsed), "")

	switch {
	case m.done && m.err != nil:
		b = append(b, sWarn.Width(w).Render(m.err.Error()), "")
	case m.done:
		for _, warn := range m.warnings {
			b = append(b, sWarn.Width(w).Render("! "+warn))
		}
		if len(m.warnings) > 0 {
			b = append(b, sDim.Render("Esos extras los podés instalar después con paru. El detalle está en el log."))
		}
		if m.opts.DryRun {
			b = append(b, sText.Render("Era el modo de prueba: no se tocó nada. Los comandos están en el log."))
		} else {
			b = append(b, sText.Render("Sacá el USB y reiniciá con: ")+sBright.Render("reboot"))
		}
		b = append(b, "")
	}

	// A la izquierda la lista de pasos, a la derecha las últimas líneas del log.
	room := h - len(b)
	leftW := min(34, w/3)
	var stepsCol []string
	for i, t := range m.titles {
		n := i + 1
		r := []rune(t)
		if len(r) > leftW-3 {
			t = string(r[:leftW-4]) + "…"
		}
		switch {
		case n < m.curStep || (m.done && m.err == nil):
			stepsCol = append(stepsCol, sOK.Render("✓ ")+sDim.Render(t))
		case n == m.curStep && m.err != nil:
			stepsCol = append(stepsCol, sWarn.Render("✗ "+t))
		case n == m.curStep:
			stepsCol = append(stepsCol, sAccent.Render("◐ ")+sBright.Render(t))
		default:
			stepsCol = append(stepsCol, sFaint.Render("· "+t))
		}
	}
	if len(stepsCol) > room && m.curStep > 0 { // que el paso actual quede a la vista
		from := min(max(m.curStep-room/2, 0), len(stepsCol)-room)
		stepsCol = stepsCol[max(from, 0):]
	}
	logW := w - leftW - 2
	var logLines []string
	for _, l := range m.lines {
		r := []rune(l)
		if len(r) > logW-4 {
			l = string(r[:logW-5]) + "…"
		}
		logLines = append(logLines, sDim.Render(l))
	}
	if len(logLines) == 0 {
		logLines = []string{sFaint.Render("esperando salida…")}
	}
	logBox := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cLine).Padding(0, 1).
		Width(logW - 2).Render(strings.Join(logLines, "\n"))
	cols := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(leftW).MaxHeight(max(room, 1)).Render(strings.Join(stepsCol, "\n")), "  ", logBox)
	b = append(b, cols)
	return strings.Join(b, "\n")
}

// progressBar es la barra de avance: rosa lo hecho, gris lo que falta.
func progressBar(w int, pct float64) string {
	pct = min(max(pct, 0), 1) // antes del primer paso el avance puede dar negativo
	done := int(pct*float64(w) + 0.5)
	return sAccent.Render(strings.Repeat("█", done)) +
		lipgloss.NewStyle().Foreground(cLine).Render(strings.Repeat("█", w-done))
}

func shellLabel(id string) string {
	for _, it := range shellItems {
		if it.Value == id {
			return it.Label
		}
	}
	return "Ninguna"
}
