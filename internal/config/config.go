// Package config guarda todo lo que la persona elige en el instalador.
package config

import (
	"errors"
	"regexp"
	"strings"

	"github.com/craozy/os-installer/internal/lang"
)

// DiskMode es la forma de preparar el disco.
type DiskMode int

const (
	ModeAuto   DiskMode = iota // borra un disco entero
	ModeDual                   // usa el espacio libre junto a Windows
	ModeManual                 // la persona elige cada partición
)

func (m DiskMode) String() string {
	switch m {
	case ModeDual:
		return "Junto a Windows"
	case ModeManual:
		return "Manual"
	default:
		return "Automático"
	}
}

// Partition es una partición en modo manual.
type Partition struct {
	Path    string // /dev/nvme0n1p5 (vacío si es nueva y todavía no existe)
	Disk    string // /dev/nvme0n1
	Size    string // texto para mostrar: "1 GB", "libre"
	FS      string // fat32 btrfs ext4 xfs f2fs swap ntfs
	Mount   string // "", "/", "/boot", "/home", "/var", "swap"
	Format  bool
	Windows bool
	New     bool // se crea en el espacio libre del disco
	SizeGB  int  // solo para nuevas: tamaño en GB; 0 = todo lo que queda libre
	Delete  bool // solo para existentes: se borra antes de crear las nuevas
	Bytes   int64
}

// Config es el pedido completo.
type Config struct {
	Lang     string // idioma de la interfaz y del log: "en" o "es" (vacío = español)
	Locale   string // es_AR.UTF-8
	Keymap   string // latam es us-intl us
	Timezone string // America/Argentina/Buenos_Aires

	Mode   DiskMode
	Disk   string // auto y dual: /dev/sda
	RootFS string // auto y dual: btrfs ext4 xfs f2fs
	Parts  []Partition

	Bootloader string // limine systemd-boot grub refind
	Kernel     string // linux-cachyos ...
	GPU        string // auto nvidia amd-intel vm
	WM         string // hyprland niri mangowc sway

	// DesktopShell es la shell del escritorio: none dms caelestia serpantinum.
	DesktopShell string

	Hostname         string
	FullName         string
	User             string
	Password         string
	SameRootPassword bool

	Packages  []string // ids de paquetes extra (kitty, firefox, folio...)
	CraftApps bool
}

var userRe = regexp.MustCompile(`^[a-z_][a-z0-9_-]*$`)

// Validate revisa que el pedido se pueda instalar.
func (c Config) Validate() error {
	l := lang.Of(c.Lang)
	var errs []string
	if c.Hostname == "" {
		errs = append(errs, l.T("falta el nombre del equipo"))
	}
	if !userRe.MatchString(c.User) {
		errs = append(errs, l.T("el usuario tiene que ir en minúsculas, sin espacios"))
	}
	if c.Password == "" {
		errs = append(errs, l.T("falta la contraseña"))
	}
	switch c.Mode {
	case ModeAuto, ModeDual:
		if c.Disk == "" {
			errs = append(errs, l.T("falta elegir el disco"))
		}
	case ModeManual:
		errs = append(errs, ManualErrors(c.Parts, l)...)
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// ManualErrors devuelve los problemas del particionado manual (vacío si está todo bien).
func ManualErrors(parts []Partition, l lang.Lang) []string {
	var errs []string
	seen := map[string]bool{}
	var root, boot *Partition
	for i := range parts {
		p := &parts[i]
		if p.Windows && (p.Format || p.Delete) {
			errs = append(errs, l.F("%s es de Windows: no se puede formatear ni borrar", p.Path))
		}
		if p.Delete || p.Mount == "" || p.Mount == "swap" {
			continue
		}
		if seen[p.Mount] {
			errs = append(errs, l.F("%s está repetido", p.Mount))
		}
		seen[p.Mount] = true
		switch p.Mount {
		case "/":
			root = p
		case "/boot":
			boot = p
		}
	}
	if root == nil {
		errs = append(errs, l.T("falta asignar / (raíz)"))
	}
	if boot == nil {
		errs = append(errs, l.T("falta /boot (EFI)"))
	} else if boot.FS != "fat32" {
		errs = append(errs, l.T("/boot tiene que ser fat32"))
	}
	return errs
}
