package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/lang"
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
	if err := config.ManualErrors(c.Parts, lang.ES); len(err) > 0 {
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
	m := New(sysinfo.Demo(), Options{DryRun: true, Lang: "es"})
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
	m := New(sysinfo.Demo(), Options{DryRun: true, Lang: "es"})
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

// TestDataTranslated controla los textos de las tablas, que se traducen al
// dibujarlos (los T("…") del código los controla el test de lang).
func TestDataTranslated(t *testing.T) {
	var texts []string
	for _, s := range steps {
		texts = append(texts, s.Label, s.Title, s.Desc)
	}
	for _, list := range [][]item{bootItems, kernelItems, gpuItems, wmItems, shellItems, fsItems} {
		for _, it := range list {
			texts = append(texts, it.Detail, it.Tag)
		}
	}
	for _, list := range [][]item{keymapItems, gpuItems, shellItems} {
		for _, it := range list {
			texts = append(texts, it.Label)
		}
	}
	for _, p := range pkgDefaults {
		texts = append(texts, p.Sub)
	}
	texts = append(texts, pkgCats...)
	texts = append(texts, userLabels...)
	texts = append(texts, modeNames...)
	texts = append(texts, modeDetails...)
	for _, s := range catShort {
		texts = append(texts, s)
	}
	for _, s := range texts {
		if s != "" && !lang.Known(s) {
			t.Errorf("falta la traducción de %q", s)
		}
	}
}

func TestLanguageSwitch(t *testing.T) {
	m := New(sysinfo.Demo(), Options{DryRun: true})
	if !strings.Contains(m.View(), "Let's install CachyOS") || m.Config().Locale != "en_US.UTF-8" {
		t.Fatal("el instalador tiene que arrancar en inglés, con English (US) marcado")
	}
	m = press(t, m, tea.KeyMsg{Type: tea.KeyRight}) // Español
	if !strings.Contains(m.View(), "Instalemos CachyOS") || m.Config().Locale != "es_AR.UTF-8" || m.Config().Lang != "es" {
		t.Fatal("con → tiene que pasar a español, con Español (Argentina) marcado")
	}
	if m.Config().Keymap != "us" {
		t.Error("cambiar el idioma no tiene que tocar el teclado")
	}
	// En español, el plan (lo que se ve mientras instala) también va en español.
	m = walkTo(t, m, sUser)
	m = fillUser(t, m)
	m = walkTo(t, m, sConfirm)
	if !strings.Contains(m.View(), "Revisá antes de instalar") {
		t.Error("Confirmar tendría que estar en español")
	}
	if text := plan.Text(plan.Build(m.Config(), m.sys)); !strings.Contains(text, "# Preparando los discos") {
		t.Error("los pasos de la instalación tendrían que estar en español")
	}
	// Y en inglés.
	en := New(sysinfo.Demo(), Options{DryRun: true, Lang: "en"})
	en = walkTo(t, en, sUser)
	en = fillUser(t, en)
	en = walkTo(t, en, sConfirm)
	if !strings.Contains(en.View(), "Review before installing") {
		t.Error("Confirm tendría que estar en inglés")
	}
	if text := plan.Text(plan.Build(en.Config(), en.sys)); !strings.Contains(text, "# Preparing the disks") {
		t.Error("los pasos de la instalación tendrían que estar en inglés")
	}
}
