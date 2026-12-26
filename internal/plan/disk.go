package plan

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/lang"
	"github.com/craozy/os-installer/internal/sysinfo"
)

// diskResult es lo que el resto del plan necesita saber del disco.
type diskResult struct {
	Steps   []Step
	RootDev string
	RootFS  string
	ESPDev  string
	ESPDisk string
	ESPNum  int
	Subvol  bool // raíz en el subvolumen @ de btrfs
	Wiped   string
}

// touchedDisks son los discos en los que se va a borrar, crear o formatear algo.
func touchedDisks(c config.Config) []string {
	if c.Mode != config.ModeManual {
		return []string{c.Disk}
	}
	var out []string
	seen := map[string]bool{}
	for _, p := range c.Parts {
		if (p.Delete || p.New || p.Format) && !seen[p.Disk] {
			seen[p.Disk] = true
			out = append(out, p.Disk)
		}
	}
	return out
}

// releaseStep desmonta /mnt y lo que esté en uso en los discos que se tocan
// (por ejemplo, una partición que montó el escritorio de la ISO o un intento
// anterior). Si no hay nada montado, no pasa nada.
func releaseStep(disks []string, l lang.Lang) Step {
	st := Step{Title: l.T("Preparando los discos")}
	st.Actions = append(st.Actions, Action{Shell: "umount -R " + Target + " 2>/dev/null; true"})
	for _, d := range disks {
		st.Actions = append(st.Actions, Action{Shell: "for p in $(lsblk -ln -o PATH " + d +
			" | tail -n +2); do umount -q \"$p\" 2>/dev/null; swapoff \"$p\" 2>/dev/null; done; true"})
	}
	return st
}

func diskSteps(c config.Config, sys sysinfo.Info) diskResult {
	l := lang.Of(c.Lang)
	switch c.Mode {
	case config.ModeDual:
		disk, _ := sys.Disk(c.Disk)
		n := disk.MaxPartNum() + 1
		return newLayout(c.Disk, c.RootFS, n, false, l)
	case config.ModeManual:
		return manualLayout(c, sys)
	default:
		r := newLayout(c.Disk, c.RootFS, 1, true, l)
		r.Wiped = c.Disk
		return r
	}
}

// newLayout crea EFI (1 GB) + raíz. Con wipe borra antes la tabla de particiones.
func newLayout(disk, fs string, n int, wipe bool, l lang.Lang) diskResult {
	m := n + 1
	esp, root := sysinfo.PartPath(disk, n), sysinfo.PartPath(disk, m)
	part := Step{Title: l.F("Particionando %s", disk)}
	if wipe {
		part.Actions = append(part.Actions, run("sgdisk", "--zap-all", disk))
	}
	part.Actions = append(part.Actions,
		run("sgdisk",
			fmt.Sprintf("-n%d:0:+1G", n), fmt.Sprintf("-t%d:ef00", n), fmt.Sprintf("-c%d:EFI-CachyOS", n),
			fmt.Sprintf("-n%d:0:0", m), fmt.Sprintf("-t%d:8300", m), fmt.Sprintf("-c%d:cachyos", m),
			disk),
		run("partprobe", disk),
		run("udevadm", "settle"),
	)
	format := Step{Title: l.T("Formateando particiones"), Actions: []Action{mkfs(esp, "fat32"), mkfs(root, fs)}}
	mount := Step{Title: l.T("Montando el sistema nuevo")}
	mount.Actions = append(mount.Actions, mountRoot(root, fs, true)...)
	mount.Actions = append(mount.Actions,
		run("mkdir", "-p", Target+"/boot"),
		run("mount", esp, Target+"/boot"),
	)
	return diskResult{
		Steps:   []Step{part, format, mount},
		RootDev: root, RootFS: fs, ESPDev: esp, ESPDisk: disk, ESPNum: n,
		Subvol: fs == "btrfs",
	}
}

func mkfs(dev, fs string) Action {
	switch fs {
	case "fat32":
		return run("mkfs.fat", "-F32", dev)
	case "btrfs":
		return run("mkfs.btrfs", "-f", "-L", "cachyos", dev)
	case "xfs":
		return run("mkfs.xfs", "-f", dev)
	case "f2fs":
		return run("mkfs.f2fs", "-f", dev)
	case "swap":
		return run("mkswap", dev)
	default:
		return run("mkfs.ext4", "-F", dev)
	}
}

const btrfsOpts = "compress=zstd,noatime"

// mountRoot monta la raíz en /mnt. Con btrfs y subvols crea @, @home, @cache y @log.
func mountRoot(dev, fs string, subvols bool) []Action {
	if fs != "btrfs" {
		return []Action{run("mount", dev, Target)}
	}
	if !subvols {
		return []Action{run("mount", "-o", btrfsOpts, dev, Target)}
	}
	vols := []struct{ name, dir string }{{"@home", "/home"}, {"@cache", "/var/cache"}, {"@log", "/var/log"}}
	acts := []Action{
		run("mount", dev, Target),
		run("btrfs", "subvolume", "create", Target+"/@"),
	}
	for _, v := range vols {
		acts = append(acts, run("btrfs", "subvolume", "create", Target+"/"+v.name))
	}
	acts = append(acts,
		run("umount", Target),
		run("mount", "-o", "subvol=@,"+btrfsOpts, dev, Target),
	)
	for _, v := range vols {
		acts = append(acts,
			run("mkdir", "-p", Target+v.dir),
			run("mount", "-o", "subvol="+v.name+","+btrfsOpts, dev, Target+v.dir),
		)
	}
	return acts
}

// probe le avisa al sistema que cambió la tabla de particiones, disco por disco
// (sin argumento, partprobe revisa todos y falla con el USB de la ISO, que está en uso).
func probe(disks []string) []Action {
	var acts []Action
	for _, d := range disks {
		acts = append(acts, run("partprobe", d))
	}
	return append(acts, run("udevadm", "settle"))
}

// splitPart separa "/dev/nvme0n1p5" en ("/dev/nvme0n1", 5).
func splitPart(path string) (string, int) {
	i := len(path)
	for i > 0 && path[i-1] >= '0' && path[i-1] <= '9' {
		i--
	}
	n, _ := strconv.Atoi(path[i:])
	base := path[:i]
	if strings.HasSuffix(base, "p") && len(base) > 1 && base[len(base)-2] >= '0' && base[len(base)-2] <= '9' {
		base = base[:len(base)-1]
	}
	return base, n
}

func typeCode(p config.Partition) string {
	switch {
	case p.Mount == "/boot":
		return "ef00"
	case p.FS == "swap":
		return "8200"
	default:
		return "8300"
	}
}

func manualLayout(c config.Config, sys sysinfo.Info) diskResult {
	l := lang.Of(c.Lang)
	parts := make([]config.Partition, len(c.Parts))
	copy(parts, c.Parts)

	// Particiones nuevas: cada una usa el espacio libre que queda en su disco.
	// Primero se borran las particiones marcadas, para liberar su espacio.
	var steps []Step
	del := Step{Title: l.T("Borrando particiones")}
	for _, p := range parts {
		if p.Delete && !p.Windows && !p.New {
			disk, n := splitPart(p.Path)
			del.Actions = append(del.Actions, run("sgdisk", fmt.Sprintf("-d%d", n), disk))
		}
	}
	if len(del.Actions) > 0 {
		del.Actions = append(del.Actions, probe(touchedDisks(c))...)
		steps = append(steps, del)
	}

	// Primero las de tamaño fijo y al final las que usan "todo lo libre".
	create := Step{Title: l.T("Creando particiones nuevas")}
	next := map[string]int{}
	order := make([]int, 0, len(parts))
	for i := range parts {
		if parts[i].New && parts[i].SizeGB > 0 {
			order = append(order, i)
		}
	}
	for i := range parts {
		if parts[i].New && parts[i].SizeGB == 0 {
			order = append(order, i)
		}
	}
	for _, i := range order {
		p := &parts[i]
		if _, ok := next[p.Disk]; !ok {
			d, _ := sys.Disk(p.Disk)
			next[p.Disk] = d.MaxPartNum() + 1
		}
		n := next[p.Disk]
		next[p.Disk]++
		p.Path = sysinfo.PartPath(p.Disk, n)
		end := "0"
		if p.SizeGB > 0 {
			end = fmt.Sprintf("+%dG", p.SizeGB)
		}
		create.Actions = append(create.Actions, run("sgdisk",
			fmt.Sprintf("-n%d:0:%s", n, end), fmt.Sprintf("-t%d:%s", n, typeCode(*p)), p.Disk))
	}
	if len(create.Actions) > 0 {
		create.Actions = append(create.Actions, probe(touchedDisks(c))...)
		steps = append(steps, create)
	}

	format := Step{Title: l.T("Formateando particiones")}
	for _, p := range parts {
		if p.Format && !p.Windows && !p.Delete {
			format.Actions = append(format.Actions, mkfs(p.Path, p.FS))
		}
	}
	if len(format.Actions) > 0 {
		steps = append(steps, format)
	}

	res := diskResult{}
	mount := Step{Title: l.T("Montando el sistema nuevo")}
	var others []config.Partition
	for _, p := range parts {
		if p.Delete {
			continue
		}
		switch p.Mount {
		case "/":
			res.RootDev, res.RootFS = p.Path, p.FS
			mount.Actions = append(mount.Actions, mountRoot(p.Path, p.FS, false)...)
		case "":
		default:
			others = append(others, p)
		}
	}
	sort.Slice(others, func(i, j int) bool {
		return strings.Count(others[i].Mount, "/") < strings.Count(others[j].Mount, "/")
	})
	for _, p := range others {
		if p.Mount == "swap" {
			mount.Actions = append(mount.Actions, run("swapon", p.Path))
			continue
		}
		mount.Actions = append(mount.Actions,
			run("mkdir", "-p", Target+p.Mount),
			run("mount", p.Path, Target+p.Mount))
		if p.Mount == "/boot" {
			res.ESPDev = p.Path
			res.ESPDisk, res.ESPNum = splitPart(p.Path)
		}
	}
	res.Steps = append(steps, mount)
	return res
}
