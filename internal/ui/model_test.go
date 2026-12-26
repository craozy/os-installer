package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/plan"
	"github.com/craozy/os-installer/internal/sysinfo"
)

func press(t *testing.T, m Model, keys ...tea.KeyMsg) Model {
	t.Helper()
	for _, k := range keys {
		next, _ := m.Update(k)
		m = next.(Model)
		_ = m.View() // que dibujar nunca falle
	}
	return m
}

var (
	enter = tea.KeyMsg{Type: tea.KeyEnter}
	tab   = tea.KeyMsg{Type: tea.KeyTab}
)

func typeText(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

// walkTo avanza con enter hasta llegar a la pantalla pedida.
func walkTo(t *testing.T, m Model, target stepID) Model {
	t.Helper()
	for m.step < target {
		before := m.step
		m = press(t, m, enter)
		if m.step == before {
			t.Fatalf("no pudo avanzar desde %s: %s", steps[before].Label, m.msg)
		}
	}
	return m
}

func fillUser(t *testing.T, m Model) Model {
	// El foco arranca en "Nombre completo"; tab pasa a Usuario, Contraseña y Repetir.
	return press(t, m, tab, typeText("juan"), tab, typeText("clave"), tab, typeText("clave"), enter)
}

func TestWalkHappyPath(t *testing.T) {
	m := New(sysinfo.Demo(), Options{DryRun: true})
	m = walkTo(t, m, sUser)
	m = fillUser(t, m)
	m = walkTo(t, m, sConfirm)
	c := m.Config()
	if err := c.Validate(); err != nil {
		t.Fatalf("la config debería ser válida: %v", err)
	}
	if c.Mode != config.ModeAuto || c.Disk != "/dev/sda" || c.User != "juan" || c.Bootloader != "limine" {
		t.Errorf("config inesperada: %+v", c)
	}
	if c.Locale != "en_US.UTF-8" || c.Keymap != "us" || c.Timezone != "America/Argentina/Buenos_Aires" || c.Hostname != "arch" {
		t.Errorf("valores por defecto inesperados: idioma %s, teclado %s, zona %s, equipo %s", c.Locale, c.Keymap, c.Timezone, c.Hostname)
	}
}

func TestWalkDual(t *testing.T) {
	m := New(sysinfo.Demo(), Options{DryRun: true})
	m = walkTo(t, m, sDisk)
	m = press(t, m, tab) // Junto a Windows
	m = walkTo(t, m, sUser)
	m = fillUser(t, m)
	m = walkTo(t, m, sConfirm)
	c := m.Config()
	if c.Mode != config.ModeDual || c.Disk != "/dev/nvme0n1" {
		t.Errorf("esperaba dual en /dev/nvme0n1, dio modo %v disco %s", c.Mode, c.Disk)
	}
}

func TestInstallDryRun(t *testing.T) {
	log := filepath.Join(t.TempDir(), "install.log")
	m := New(sysinfo.Demo(), Options{DryRun: true, LogPath: log})
	m = walkTo(t, m, sUser)
	m = fillUser(t, m)
	m = walkTo(t, m, sConfirm)
	next, cmd := m.Update(enter)
	m = next.(Model)
	_ = m.View() // recién arrancada, antes del primer paso
	for cmd != nil && !m.done {
		msg := cmd()
		if msg == nil {
			break
		}
		next, cmd = m.Update(msg)
		m = next.(Model)
		_ = m.View()
	}
	if !m.done || m.err != nil {
		t.Fatalf("la instalación de prueba debería terminar bien: done=%v err=%v", m.done, m.err)
	}
	b, err := os.ReadFile(log)
	if err != nil || !strings.Contains(string(b), "pacstrap -K /mnt") {
		t.Errorf("el log debería tener los comandos: %v", err)
	}
}

func TestWalkManualEmptyDisk(t *testing.T) {
	sys := sysinfo.Info{UEFI: true, Disks: []sysinfo.Disk{{Path: "/dev/vda", Size: "60 GB", SizeBytes: 60 << 30, FreeBytes: 60 << 30}}}
	m := New(sys, Options{DryRun: true})
	m = walkTo(t, m, sDisk)
	m = press(t, m, tab, tab, typeText("N"), typeText("n")) // /boot 1 GB y / con el resto
	m = walkTo(t, m, sUser)
	m = fillUser(t, m)
	m = walkTo(t, m, sConfirm)
	if err := m.Config().Validate(); err != nil {
		t.Fatalf("la config manual debería ser válida: %v", err)
	}
}

func TestWalkManualDeleteAndTypedSize(t *testing.T) {
	m := New(sysinfo.Demo(), Options{DryRun: true})
	m = walkTo(t, m, sDisk)
	down := tea.KeyMsg{Type: tea.KeyDown}
	key := func(s string) tea.KeyMsg { return typeText(s) }
	m = press(t, m, tab, tab, down, down, down, down, down)       // sda1
	m = press(t, m, key("d"), down, key("n"))                     // borrar sda1, /boot 1 GB
	m = press(t, m, down, key("n"), key("s"), key("50"), enter)   // / de 50 GB
	m = press(t, m, down, key("n"), key("m"), key("m"), key("m")) // /home con el resto
	c := m.Config()
	if err := config.ManualErrors(c.Parts); len(err) > 0 {
		t.Fatalf("el particionado debería ser válido: %v", err)
	}
	text := plan.Text(plan.Build(c, m.sys))
	for _, want := range []string{"sgdisk -d1 /dev/sda", "-n3:0:+50G", "mkfs.fat -F32 /dev/sda2", "mount /dev/sda4 /mnt/home"} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %q en el plan", want)
		}
	}
}

func TestDefaultPackages(t *testing.T) {
	c := New(sysinfo.Demo(), Options{DryRun: true}).Config()
	want := map[string]bool{"kitty": true, "zsh": true, "zen-browser": true, "flea": true, "git": true, "neovim": true, "btop": true, "bluez": true, "mpv": true}
	if len(c.Packages) != len(want) || c.CraftApps {
		t.Fatalf("paquetes por defecto inesperados: %v craft=%v", c.Packages, c.CraftApps)
	}
	for _, p := range c.Packages {
		if !want[p] {
			t.Errorf("%s no debería venir marcado", p)
		}
	}
}

func TestWalkDesktopShell(t *testing.T) {
	m := New(sysinfo.Demo(), Options{DryRun: true})
	m = walkTo(t, m, sShell)
	m = press(t, m, tea.KeyMsg{Type: tea.KeyDown}) // DankMaterialShell
	m = walkTo(t, m, sUser)
	m = fillUser(t, m)
	m = walkTo(t, m, sConfirm)
	c := m.Config()
	if c.DesktopShell != "dms" {
		t.Fatalf("esperaba dms, dio %q", c.DesktopShell)
	}
	text := plan.Text(plan.Build(c, m.sys))
	for _, want := range []string{"dux-shell", "dms run", "Shell del escritorio"} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %q en el plan", want)
		}
	}
	if repo, _ := plan.Packages(c); contains2(repo, "waybar") {
		t.Error("con una shell elegida no hace falta waybar")
	}
}

func contains2(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestEngramNeedsAnAgent(t *testing.T) {
	m := New(sysinfo.Demo(), Options{DryRun: true})
	m.step = sPkgs
	toggle := func(id string) {
		for pos, i := range m.pkgOrder() {
			if m.pkgs[i].ID == id {
				m.pkgCur = pos
			}
		}
		m = press(t, m, typeText(" "))
	}
	toggle(engramID)
	if contains2(m.Config().Packages, "engram") {
		t.Fatal("sin agentes, Engram no se puede marcar")
	}
	toggle("claude")
	toggle(engramID)
	if p := m.Config().Packages; !contains2(p, "engram") || !contains2(p, "claude") {
		t.Fatalf("con Claude Code, Engram se tiene que poder marcar: %v", p)
	}
}

func TestManualScrollsInSmallTerminal(t *testing.T) {
	m := New(sysinfo.Demo(), Options{DryRun: true})
	m.width, m.height = 100, 24
	m = walkTo(t, m, sDisk)
	m = press(t, m, tab, tab) // Manual
	m.manualCur = len(m.manualRows()) - 1
	view := m.View()
	if lipgloss.Height(view) > m.height {
		t.Errorf("la pantalla mide %d líneas y la terminal %d", lipgloss.Height(view), m.height)
	}
	var cursor string
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, "›") && strings.Contains(l, "espacio libre") {
			cursor = l
		}
	}
	if cursor == "" || !strings.Contains(view, "↑") || !strings.Contains(view, "/dev/sda") {
		t.Errorf("con la terminal chica, la última fila y su disco se tienen que ver:\n%s", view)
	}
}
