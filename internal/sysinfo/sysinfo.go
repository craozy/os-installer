// Package sysinfo detecta el hardware: discos, Windows, RAM, placa de video.
package sysinfo

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	typeESP     = "c12a7328-f81f-11d2-ba4b-00a0c93ec93b"
	typeMSR     = "e3c9e316-0b5c-4db8-817d-f92df00215ae"
	gib         = 1 << 30
	lsblkFields = "NAME,PATH,SIZE,TYPE,FSTYPE,PARTTYPE,PARTN,LABEL,MODEL,ROTA,TRAN"
	// liveMount es donde la ISO live de CachyOS (archiso) monta el USB de arranque.
	liveMount = "/run/archiso/bootmnt"
)

// Part es una partición que ya existe.
type Part struct {
	Path, Size, FS, PartType, Label string
	SizeBytes                       int64
	Num                             int
	IsESP, IsWindows                bool
}

// Disk es un disco físico.
type Disk struct {
	Path, Model, Size    string
	SizeBytes, FreeBytes int64
	Rotational           bool
	Transport            string // usb, nvme, sata...
	LiveUSB              bool   // parece el USB del instalador (Ventoy o ISO grabada)
	Parts                []Part
	HasWindows           bool
}

// Kind devuelve "USB", "SSD" o "HDD".
func (d Disk) Kind() string {
	if d.Transport == "usb" {
		return "USB"
	}
	if d.Rotational {
		return "HDD"
	}
	return "SSD"
}

// WindowsESP devuelve la partición EFI de Windows de este disco, si hay.
func (d Disk) WindowsESP() (Part, bool) {
	for _, p := range d.Parts {
		if p.IsESP && p.IsWindows {
			return p, true
		}
	}
	return Part{}, false
}

// MaxPartNum es el número de partición más alto del disco.
func (d Disk) MaxPartNum() int {
	n := 0
	for _, p := range d.Parts {
		if p.Num > n {
			n = p.Num
		}
	}
	return n
}

// Info es todo lo que se detectó.
type Info struct {
	UEFI, Online bool
	RAM, GPU     string
	Disks        []Disk
}

// Disk busca un disco por ruta.
func (i Info) Disk(path string) (Disk, bool) {
	for _, d := range i.Disks {
		if d.Path == path {
			return d, true
		}
	}
	return Disk{}, false
}

// WindowsESPs devuelve todas las EFI de Windows de todos los discos.
func (i Info) WindowsESPs() []Part {
	var out []Part
	for _, d := range i.Disks {
		if p, ok := d.WindowsESP(); ok {
			out = append(out, p)
		}
	}
	return out
}

// PartPath arma el nombre de una partición: sda + 1 = sda1, nvme0n1 + 5 = nvme0n1p5.
func PartPath(disk string, n int) string {
	last := disk[len(disk)-1]
	if last >= '0' && last <= '9' {
		return fmt.Sprintf("%sp%d", disk, n)
	}
	return fmt.Sprintf("%s%d", disk, n)
}

// HumanSize muestra bytes como "199 GB" o "100 MB".
func HumanSize(b int64) string {
	switch {
	case b >= 1000*gib:
		return fmt.Sprintf("%.0f TB", float64(b)/float64(1<<40))
	case b >= gib:
		return fmt.Sprintf("%d GB", b/gib)
	default:
		return fmt.Sprintf("%d MB", b/(1<<20))
	}
}

// flexBool acepta true/false y también "1"/"0" (lsblk viejo).
type flexBool bool

func (f *flexBool) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	*f = flexBool(s == "true" || s == "1")
	return nil
}

// flexInt acepta números y números entre comillas.
type flexInt int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" || s == "" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	*f = flexInt(n)
	return err
}

type lsblkDev struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"`
	Size     flexInt    `json:"size"`
	Type     string     `json:"type"`
	FSType   *string    `json:"fstype"`
	PartType *string    `json:"parttype"`
	PartN    flexInt    `json:"partn"`
	Label    *string    `json:"label"`
	Model    *string    `json:"model"`
	Rota     flexBool   `json:"rota"`
	Tran     *string    `json:"tran"`
	Children []lsblkDev `json:"children"`
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// ParseLsblk lee la salida de `lsblk -J -b -o NAME,PATH,SIZE,TYPE,FSTYPE,PARTTYPE,PARTN,LABEL,MODEL,ROTA`.
func ParseLsblk(data []byte) ([]Disk, error) {
	var out struct {
		Devices []lsblkDev `json:"blockdevices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	var disks []Disk
	for _, d := range out.Devices {
		if d.Type != "disk" || strings.HasPrefix(d.Name, "zram") || strings.HasPrefix(d.Name, "ram") || strings.HasPrefix(d.Name, "loop") {
			continue // zram es memoria comprimida (swap de la ISO), no un disco
		}
		disk := Disk{Path: d.Path, Model: str(d.Model), SizeBytes: int64(d.Size), Rotational: bool(d.Rota), Transport: str(d.Tran)}
		used := int64(0)
		for _, c := range d.Children {
			if c.Type != "part" {
				continue
			}
			p := Part{
				Path: c.Path, FS: str(c.FSType), PartType: strings.ToLower(str(c.PartType)),
				Label: str(c.Label), SizeBytes: int64(c.Size), Num: int(c.PartN),
			}
			if p.FS == "vfat" {
				p.FS = "fat32"
			}
			p.Size = HumanSize(p.SizeBytes)
			p.IsESP = p.PartType == typeESP
			if p.FS == "ntfs" || p.PartType == typeMSR {
				disk.HasWindows = true
			}
			if p.Label == "VTOYEFI" || p.Label == "Ventoy" || p.FS == "iso9660" {
				disk.LiveUSB = true
			}
			used += p.SizeBytes
			disk.Parts = append(disk.Parts, p)
		}
		if disk.HasWindows {
			for i := range disk.Parts {
				if disk.Parts[i].IsESP || disk.Parts[i].FS == "ntfs" || disk.Parts[i].PartType == typeMSR {
					disk.Parts[i].IsWindows = true
				}
			}
		}
		// 1 MiB de margen que siempre queda al principio y al final del disco.
		disk.FreeBytes = disk.SizeBytes - used - 2<<20
		if disk.FreeBytes < 0 {
			disk.FreeBytes = 0
		}
		disk.Size = HumanSize(disk.SizeBytes)
		disks = append(disks, disk)
	}
	return disks, nil
}

//go:embed demo_lsblk.json
var demoLsblk []byte

// Demo devuelve la máquina de ejemplo de la maqueta (para --demo).
func Demo() Info {
	disks, _ := ParseLsblk(demoLsblk)
	return Info{UEFI: true, Online: true, RAM: "16 GB", GPU: "Red Hat VirtIO GPU", Disks: disks}
}

// Detect lee el sistema real.
func Detect() Info {
	info := Info{}
	_, err := os.Stat("/sys/firmware/efi")
	info.UEFI = err == nil
	info.RAM = readRAM()
	info.GPU = readGPU()
	info.Online = checkOnline()
	if out, err := exec.Command("lsblk", "-J", "-b", "-o", lsblkFields).Output(); err == nil {
		info.Disks, _ = ParseLsblk(out)
	}
	info.Disks = withoutLiveMedium(info.Disks, liveDisk())
	// Como root se puede mirar adentro de cada EFI: solo es de Windows la que
	// tiene EFI/Microsoft/Boot/bootmgfw.efi (otra EFI, por ejemplo de una
	// instalación anterior de Linux, no lo es).
	if os.Geteuid() == 0 {
		for di := range info.Disks {
			for pi := range info.Disks[di].Parts {
				p := &info.Disks[di].Parts[pi]
				if p.IsESP {
					p.IsWindows = hasWindowsBootloader(p.Path)
					if p.IsWindows {
						info.Disks[di].HasWindows = true
					}
				}
			}
		}
	}
	return info
}

func readRAM() string {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return "?"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "MemTotal:" {
			kb, _ := strconv.ParseInt(fields[1], 10, 64)
			return fmt.Sprintf("%d GB", (kb*1024+gib/2)/gib)
		}
	}
	return "?"
}

func readGPU() string {
	out, err := exec.Command("lspci").Output()
	if err != nil {
		return "" // la interfaz muestra "no detectada" en su idioma
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "VGA compatible controller") || strings.Contains(line, "3D controller") {
			if i := strings.Index(line, ": "); i >= 0 {
				return strings.TrimSpace(line[i+2:])
			}
		}
	}
	return "" // la interfaz muestra "no detectada" en su idioma
}

func checkOnline() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, "https://cachyos.org", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}

// hasWindowsBootloader monta la EFI en solo lectura y busca bootmgfw.efi.
func hasWindowsBootloader(dev string) bool {
	if os.Geteuid() != 0 {
		return false
	}
	dir, err := os.MkdirTemp("", "os-installer-esp-")
	if err != nil {
		return false
	}
	defer os.Remove(dir)
	if exec.Command("mount", "-o", "ro", dev, dir).Run() != nil {
		return false
	}
	defer exec.Command("umount", dir).Run()
	_, err = os.Stat(filepath.Join(dir, "EFI", "Microsoft", "Boot", "bootmgfw.efi"))
	return err == nil
}

// liveDisk devuelve el disco desde el que arrancó la ISO live (el USB del instalador).
func liveDisk() string {
	out, err := exec.Command("findmnt", "-n", "-o", "SOURCE", liveMount).Output()
	if err != nil {
		return ""
	}
	src := strings.TrimSpace(string(out))
	if src == "" {
		return ""
	}
	// Se sigue la cadena hacia abajo hasta el disco físico: sirve para
	// /dev/sdb1 y también para /dev/mapper/ventoy (Ventoy).
	if out, err := exec.Command("lsblk", "-s", "-n", "-l", "-o", "PATH,TYPE", src).Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && f[1] == "disk" {
				return f[0]
			}
		}
	}
	return src
}

// withoutLiveMedium saca de la lista el USB del instalador, para no borrarlo por error.
func withoutLiveMedium(disks []Disk, live string) []Disk {
	var out []Disk
	for _, d := range disks {
		if d.Path != live && !d.LiveUSB {
			out = append(out, d)
		}
	}
	return out
}
