// os-installer: instalador mínimo de CachyOS en la terminal.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/sysinfo"
	"github.com/craozy/os-installer/internal/ui"
)

// version la completa el build de la release (-X main.version=v0.1.0).
var version = "dev"

func main() {
	dryRun := flag.Bool("dry-run", false, "muestra los comandos sin ejecutar ninguno")
	demo := flag.Bool("demo", false, "usa hardware de ejemplo (implica --dry-run)")
	logPath := flag.String("log", "/tmp/os-installer.log", "archivo de log")
	showVersion := flag.Bool("version", false, "muestra la versión")
	flag.Parse()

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
			fail("os-installer tiene que correr como root. Probá con: sudo os-installer")
		}
		if !sys.UEFI {
			fail("La PC no arrancó en modo UEFI. os-installer solo instala en UEFI.")
		}
	}

	// Los colores están pensados para fondo oscuro, como la consola de la ISO.
	lipgloss.SetHasDarkBackground(true)

	m := ui.New(sys, ui.Options{DryRun: *dryRun, LogPath: *logPath, Version: version})
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fail("Error en la pantalla: " + err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "os-installer: "+msg)
	os.Exit(1)
}
