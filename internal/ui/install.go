package ui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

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
	for _, r := range rows {
		b.WriteString(sDim.Render(fmt.Sprintf("%-22s", r[0])) + sBright.Render(r[1]) + "\n")
	}
	b.WriteString("\n" + sWarn.Width(w).Render("! "+m.warnText()))
	if m.opts.DryRun {
		b.WriteString("\n\n" + sViolet.Render("i Modo de prueba: al instalar solo se muestran los comandos."))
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
		m.done, m.err, m.warnings = true, e.Err, e.Warnings
		return m, nil
	}
	return m, waitEvent(m.events)
}

func (m Model) viewInstall(w int) string {
	var b strings.Builder
	pct := 0.0
	if m.total > 0 {
		pct = float64(m.curStep-1) / float64(m.total)
		if m.done && m.err == nil {
			pct = 1
		}
	}
	m.bar.Width = max(w-10, 20)
	b.WriteString(m.bar.ViewAs(pct) + " " + sBright.Render(fmt.Sprintf("%3.0f%%", pct*100)) + "\n\n")

	switch {
	case m.done && m.err != nil:
		b.WriteString(sWarn.Render("✗ Falló el paso: "+m.curTitle) + "\n")
		b.WriteString(sWarn.Width(w).Render(m.err.Error()) + "\n")
	case m.done:
		b.WriteString(sOK.Render("✓ Instalación terminada.") + "\n")
		for _, warn := range m.warnings {
			b.WriteString(sWarn.Width(w).Render("! "+warn) + "\n")
		}
		if len(m.warnings) > 0 {
			b.WriteString(sDim.Render("Esos extras los podés instalar después con paru. El detalle está en el log.") + "\n")
		}
		if m.opts.DryRun {
			b.WriteString(sText.Render("Era el modo de prueba: no se tocó nada. Los comandos están en el log.") + "\n")
		} else {
			b.WriteString(sText.Render("Sacá el USB y reiniciá con: ") + sBright.Render("reboot") + "\n")
		}
	default:
		b.WriteString(m.spin.View() + " " + sBright.Render(fmt.Sprintf("[%d/%d] %s", m.curStep, m.total, m.curTitle)) + "\n")
	}
	b.WriteString("\n")
	for _, l := range m.lines {
		r := []rune(l)
		if len(r) > w {
			l = string(r[:w-1]) + "…"
		}
		b.WriteString(sDim.Render(l) + "\n")
	}
	b.WriteString("\n" + sDim.Render("Log completo: "+m.opts.LogPath))
	return b.String()
}

func shellLabel(id string) string {
	for _, it := range shellItems {
		if it.Value == id {
			return it.Label
		}
	}
	return "Ninguna"
}
