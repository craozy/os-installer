// os-installer: instalador mínimo de CachyOS en la terminal.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/lang"
	"github.com/craozy/os-installer/internal/sysinfo"
	"github.com/craozy/os-installer/internal/ui"
)

// version la completa el build de la release (-X main.version=v0.1.0).
var version = "dev"

func main() {
	// La ayuda de los flags va en inglés, el idioma por defecto.
	dryRun := flag.Bool("dry-run", false, "show the commands without running any")
	demo := flag.Bool("demo", false, "use sample hardware (implies --dry-run)")
	logPath := flag.String("log", "/tmp/os-installer.log", "log file")
	langFlag := flag.String("lang", "en", "installer language: en or es (it can also be changed on the welcome screen)")
	showVersion := flag.Bool("version", false, "show the version")
	flag.Parse()
	l := lang.Of(*langFlag)

	if *showVersion {
		fmt.Println("os-installer", version)
		return
	}

	var sys sysinfo.Info
	if *demo {
		*dryRun = true
		sys = sysinfo.Demo()
	} else {
		sys = sysinfo.Detect()
	}

	if !*dryRun {
		if os.Geteuid() != 0 {
			fail(l.T("os-installer tiene que correr como root. Probá con: sudo os-installer"))
		}
		if !sys.UEFI {
			fail(l.T("La PC no arrancó en modo UEFI. os-installer solo instala en UEFI."))
		}
	}

	// Los colores están pensados para fondo oscuro, como la consola de la ISO.
	lipgloss.SetHasDarkBackground(true)

	m := ui.New(sys, ui.Options{DryRun: *dryRun, LogPath: *logPath, Version: version, Lang: *langFlag})
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fail(l.F("Error en la pantalla: %s", err.Error()))
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "os-installer: "+msg)
	os.Exit(1)
}
