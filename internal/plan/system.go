package plan

import (
	"fmt"
	"strings"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/sysinfo"
)

// FolioURL es el paquete de folio (explorador de archivos de Omarchy).
// No está en el AUR: el "folio" del AUR es otro programa. Actualizar con cada versión.
const FolioURL = "https://pkgs.omarchy.org/edge/x86_64/folio-0.4.0-2-x86_64.pkg.tar.zst"

// CraftApps son las apps de oficina de ArtCraft (AUR), en versión binaria:
// se bajan ya compiladas de los releases oficiales, sin compilar nada.
var CraftApps = []string{"wordcraft-bin", "gridcraft-bin", "pdfcraft-bin", "deckcraft-bin"}

var basePackages = []string{
	"base", "base-devel", "linux-firmware", "networkmanager", "mkinitcpio",
	"pipewire", "pipewire-pulse", "wireplumber", "sudo", "paru",
	"zram-generator", "greetd", "greetd-tuigreet", "dosfstools",
	// Repositorios de CachyOS en el sistema nuevo (llaves y listas de servidores).
	"cachyos-keyring", "cachyos-mirrorlist", "cachyos-v3-mirrorlist", "cachyos-v4-mirrorlist",
}

// Para instalar más rápido.
const (
	// initramfsHook es el hook de mkinitcpio que regenera el initramfs cada vez
	// que se instala algo que lo toca (kernel, drivers). Mientras instalamos se
	// apaga y se genera una sola vez, antes del gestor de arranque.
	initramfsHook = "/etc/pacman.d/hooks/90-mkinitcpio-install.hook"

	// makepkgTmp hace que lo que se compila del AUR use todos los núcleos y no
	// pierda tiempo comprimiendo. Se borra al terminar.
	makepkgTmp     = "/etc/makepkg.conf.d/90-os-installer.conf"
	makepkgTmpConf = "# Temporal: solo mientras instala os-installer.\nMAKEFLAGS=\"-j$(nproc)\"\nPKGEXT='.pkg.tar'\n"

	// parallelDownloads deja que pacman baje 10 paquetes a la vez. Se cambia en
	// la ISO y después ese pacman.conf se copia al sistema nuevo.
	parallelDownloads = `sed -i -E '/^#?ParallelDownloads/d' /etc/pacman.conf && sed -i '/^\[options\]/a ParallelDownloads = 10' /etc/pacman.conf`

	// rankMirrors ordena los servidores por velocidad desde donde estás. La ISO
	// trae cachyos-rate-mirrors pero no lo corre sola. Solo reemplaza las listas
	// si le fue bien; si no, quedan las de la ISO.
	rankMirrors = "if command -v cachyos-rate-mirrors >/dev/null; then timeout 180 cachyos-rate-mirrors; " +
		"else echo 'no está cachyos-rate-mirrors: quedan los servidores de la ISO'; fi"
)

// asUser corre un comando como el usuario nuevo, adentro del sistema nuevo.
func asUser(c config.Config, cmd string) Action {
	return Action{Argv: []string{"arch-chroot", "-u", c.User, Target, "env", "HOME=/home/" + c.User, "bash", "-c", cmd}}
}

// minimalDesktop es lo que se instala cuando no se elige una shell del escritorio.
var minimalDesktop = []string{"waybar", "fuzzel", "mako"}

var keymaps = map[string]string{"latam": "la-latin1", "es": "es", "us-intl": "us-acentos", "us": "us"}

type wmInfo struct{ pkg, portal, cmd string }

var wms = map[string]wmInfo{
	"hyprland": {"hyprland", "xdg-desktop-portal-hyprland", "Hyprland"},
	"niri":     {"niri", "xdg-desktop-portal-gnome", "niri-session"},
	"mangowc":  {"", "xdg-desktop-portal-wlr", "mango"}, // en el AUR se llama mangowm-git
	"sway":     {"sway", "xdg-desktop-portal-wlr", "sway"},
}

// aurNames traduce el id de la pantalla al nombre real del paquete en el AUR.
var aurNames = map[string]string{"mangowc": "mangowm-git", "zen-browser": "zen-browser-bin", "claude": "claude-code", "engram": "engram-bin"}

// engramSetup es el comando de Engram para cada agente de IA (id del paquete -> nombre en engram setup).
var engramSetup = []struct{ id, agent string }{{"claude", "claude-code"}, {"opencode", "opencode"}, {"codex", "codex"}}

var extraPackages = map[string][]string{
	"bluez": {"bluez", "bluez-utils"},
	"obs":   {"obs-studio"},
	"codex": {"openai-codex"}, // repositorio oficial; opencode se llama igual que su id
	"folio": nil,              // se instala aparte, con FolioURL
}

// Packages devuelve los paquetes de los repos (pacstrap) y los que van por paru.
func Packages(c config.Config) (repo, aur []string) {
	repo = append(repo, basePackages...)
	repo = append(repo, c.Kernel, c.Kernel+"-headers")
	switch c.RootFS {
	case "btrfs":
		repo = append(repo, "btrfs-progs")
	case "xfs":
		repo = append(repo, "xfsprogs")
	case "f2fs":
		repo = append(repo, "f2fs-tools")
	}
	for _, p := range c.Parts {
		switch p.FS {
		case "btrfs":
			repo = appendOnce(repo, "btrfs-progs")
		case "xfs":
			repo = appendOnce(repo, "xfsprogs")
		case "f2fs":
			repo = appendOnce(repo, "f2fs-tools")
		}
	}
	switch c.Bootloader {
	case "limine":
		repo = append(repo, "limine", "efibootmgr")
	case "grub":
		repo = append(repo, "grub", "efibootmgr", "os-prober")
	case "refind":
		repo = append(repo, "refind")
	}
	switch c.GPU {
	case "nvidia":
		repo = append(repo, "nvidia-open-dkms", "nvidia-utils")
	case "amd-intel":
		repo = append(repo, "mesa", "vulkan-radeon", "vulkan-intel")
	case "vm":
		repo = append(repo, "mesa")
	default:
		repo = append(repo, "chwd")
	}
	wm := wms[c.WM]
	if wm.pkg != "" {
		repo = append(repo, wm.pkg)
	} else {
		aur = append(aur, aurNames[c.WM])
	}
	repo = append(repo, wm.portal)
	if c.DesktopShell == "" || c.DesktopShell == "none" {
		repo = append(repo, minimalDesktop...)
	}
	for _, id := range c.Packages {
		if name, ok := aurNames[id]; ok {
			aur = append(aur, name)
			continue
		}
		if pkgs, ok := extraPackages[id]; ok {
			repo = append(repo, pkgs...)
			continue
		}
		repo = append(repo, id)
	}
	if has(c.Packages, "engram") {
		repo = appendOnce(repo, "jq") // lo usan los hooks de Engram para Claude Code
	}
	if c.CraftApps {
		aur = append(aur, CraftApps...)
	}
	return repo, aur
}

func appendOnce(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// windowsESPs son las EFI de Windows que sobreviven a la instalación.
func windowsESPs(c config.Config, sys sysinfo.Info, d diskResult) []string {
	var out []string
	for _, p := range sys.WindowsESPs() {
		if d.Wiped != "" && strings.HasPrefix(p.Path, d.Wiped) {
			continue // modo automático sobre el disco de Windows: se borró
		}
		formatted := false
		for _, mp := range c.Parts {
			if mp.Path == p.Path && mp.Format {
				formatted = true
			}
		}
		if !formatted {
			out = append(out, p.Path)
		}
	}
	return out
}

func systemSteps(c config.Config, sys sysinfo.Info, d diskResult) []Step {
	repo, aur := Packages(c)
	wins := windowsESPs(c, sys, d)
	var steps []Step

	steps = append(steps, Step{Title: "Preparando las descargas", Actions: []Action{
		optional(sh(parallelDownloads)),
		optional(sh(rankMirrors)),
		// Se apaga en la ISO (pacstrap usa sus hooks) y en el sistema nuevo (chwd y
		// otros instalan desde adentro). Si no se pudiera, solo tarda un poco más.
		optional(sh("mkdir -p /etc/pacman.d/hooks " + Target + "/etc/pacman.d/hooks && ln -sf /dev/null " + initramfsHook +
			" && ln -sf /dev/null " + Target + initramfsHook)),
	}})
	steps = append(steps, Step{Title: "Instalando paquetes (pacstrap)", Actions: []Action{
		run(append([]string{"pacstrap", "-K", Target}, repo...)...),
	}})
	// pacstrap usa la configuración de la ISO (con los repos de CachyOS), pero el
	// sistema nuevo queda con el pacman.conf de Arch puro. Sin esto, todo lo que
	// se instale después (chwd, paru) no encuentra los paquetes de CachyOS.
	steps = append(steps, Step{Title: "Repositorios de CachyOS", Actions: []Action{
		run("cp", "-f", "/etc/pacman.conf", Target+"/etc/pacman.conf"),
		sh("cp -f /etc/pacman.d/*mirrorlist " + Target + "/etc/pacman.d/"), // sin las copias -backup
		write(makepkgTmp, makepkgTmpConf),
		chroot("pacman-key", "--populate", "archlinux", "cachyos"),
		chroot("pacman", "-Sy"),
	}})
	steps = append(steps, Step{Title: "Generando fstab", Actions: []Action{
		sh("genfstab -U " + Target + " >> " + Target + "/etc/fstab"),
	}})

	locale := c.Locale
	steps = append(steps, Step{Title: "Idioma, teclado y zona horaria", Actions: []Action{
		chroot("ln", "-sf", "/usr/share/zoneinfo/"+c.Timezone, "/etc/localtime"),
		chroot("hwclock", "--systohc"),
		write("/etc/locale.gen", locale+" UTF-8\nen_US.UTF-8 UTF-8\n"),
		chroot("locale-gen"),
		write("/etc/locale.conf", "LANG="+locale+"\n"),
		write("/etc/vconsole.conf", "KEYMAP="+keymaps[c.Keymap]+"\n"),
		write("/etc/hostname", c.Hostname+"\n"),
		write("/etc/hosts", "127.0.0.1 localhost\n::1 localhost\n127.0.1.1 "+c.Hostname+".localdomain "+c.Hostname+"\n"),
	}})

	users := []Action{
		chroot("useradd", "-m", "-G", "wheel", "-c", c.FullName, c.User),
		withStdin(chroot("chpasswd"), c.User+":"+c.Password+"\n"),
		write("/etc/sudoers.d/10-wheel", "%wheel ALL=(ALL:ALL) ALL\n"),
	}
	if c.SameRootPassword {
		users = append(users, withStdin(chroot("chpasswd"), "root:"+c.Password+"\n"))
	} else {
		users = append(users, chroot("passwd", "-l", "root"))
	}
	steps = append(steps, Step{Title: "Usuario y contraseñas", Actions: users})

	if c.GPU == "auto" {
		// Opcional: si chwd falla, el sistema arranca igual con mesa y se corre después.
		steps = append(steps, Step{Title: "Drivers de video (chwd)", Actions: []Action{optional(chroot("chwd", "-a"))}})
	}

	services := []string{"NetworkManager", "greetd"}
	if has(c.Packages, "bluez") {
		services = append(services, "bluetooth")
	}
	steps = append(steps, Step{Title: "Servicios e inicio de sesión", Actions: []Action{
		write("/etc/systemd/zram-generator.conf", "[zram0]\nzram-size = ram / 2\ncompression-algorithm = zstd\n"),
		write("/etc/greetd/config.toml", fmt.Sprintf(
			"[terminal]\nvt = 1\n\n[default_session]\ncommand = \"tuigreet --time --remember --asterisks --cmd %s\"\nuser = \"greeter\"\n",
			wms[c.WM].cmd)),
		chroot(append([]string{"systemctl", "enable"}, services...)...),
	}})

	// El initramfs se genera acá una sola vez, con el kernel y los drivers ya
	// instalados. Este paso no es opcional: sin initramfs el sistema no arranca.
	steps = append(steps, Step{Title: "Generando el initramfs", Actions: []Action{
		run("rm", "-f", initramfsHook, Target+initramfsHook),
		chroot("mkinitcpio", "-P"),
	}})
	steps = append(steps, Step{Title: "Gestor de arranque (" + c.Bootloader + ")", Actions: bootActions(c, d, wins)})
	if len(wins) > 0 && c.Bootloader != "systemd-boot" {
		steps[len(steps)-1].Title += " + Windows"
	}

	if len(aur) > 0 {
		// paru no corre como root: se usa el usuario nuevo con un permiso temporal de sudo.
		// Primero todos juntos (una sola consulta y descarga). Si alguno falla, se
		// reintentan de a uno los que faltan: así el resto queda y se avisa cuál no.
		sudoTmp := "/etc/sudoers.d/99-os-installer"
		paru := "paru -S --needed --noconfirm --skipreview "
		acts := []Action{
			write(sudoTmp, c.User+" ALL=(ALL) NOPASSWD: ALL\n"),
			asUser(c, paru+strings.Join(aur, " ")+" || true"),
		}
		for _, pkg := range aur {
			acts = append(acts, optional(asUser(c, "pacman -Qq "+pkg+" >/dev/null 2>&1 || "+paru+pkg)))
		}
		acts = append(acts, run("rm", "-f", Target+sudoTmp))
		steps = append(steps, Step{Title: "Paquetes extra con paru (AUR)", Actions: acts})
	}

	// Engram se configura después de instalar los agentes (algunos vienen del AUR).
	if has(c.Packages, "engram") {
		var acts []Action
		for _, e := range engramSetup {
			if has(c.Packages, e.id) {
				// Primero la configuración completa; si falla, al menos el servidor MCP.
				acts = append(acts, optional(Action{Argv: []string{"arch-chroot", "-u", c.User, Target, "env", "HOME=/home/" + c.User,
					"bash", "-c", "engram setup " + e.agent + " || engram setup " + e.agent + " --mcp-only"}}))
			}
		}
		if len(acts) > 0 {
			steps = append(steps, Step{Title: "Engram para los agentes de IA", Actions: acts})
		}
	}

	if has(c.Packages, "folio") {
		steps = append(steps, Step{Title: "Instalando folio", Actions: []Action{
			// Se baja desde afuera a /mnt/var/tmp: arch-chroot arma un /tmp vacío cada vez,
			// así que lo que se baja en un chroot no lo ve el siguiente.
			optional(sh("curl -fL -o " + Target + "/var/tmp/folio.pkg.tar.zst " + FolioURL +
				" && arch-chroot " + Target + " pacman -U --noconfirm /var/tmp/folio.pkg.tar.zst" +
				" && rm -f " + Target + "/var/tmp/folio.pkg.tar.zst")),
		}})
	}

	if st, ok := shellStep(c); ok {
		steps = append(steps, st)
	}

	steps = append(steps, Step{Title: "Terminando", Actions: []Action{
		run("rm", "-f", Target+makepkgTmp),
		run("sync"),
		// pacman-key deja andando gpg-agent adentro del sistema nuevo y no deja desmontar.
		optional(chroot("gpgconf", "--homedir", "/etc/pacman.d/gnupg", "--kill", "all")),
		sh("umount -R " + Target + " || { sleep 2; umount -R -l " + Target + "; }"),
	}})
	return steps
}

func optional(a Action) Action {
	a.Optional = true
	return a
}

func withStdin(a Action, stdin string) Action {
	a.Stdin = stdin
	return a
}

// cmdline arma las opciones del kernel; la UUID se lee al momento de instalar.
func cmdline(d diskResult) string {
	s := "root=UUID=$(blkid -s UUID -o value " + d.RootDev + ") rw"
	if d.Subvol {
		s += " rootflags=subvol=@"
	}
	return s
}

func bootActions(c config.Config, d diskResult, wins []string) []Action {
	k := c.Kernel
	switch c.Bootloader {
	case "systemd-boot":
		return []Action{
			chroot("bootctl", "--esp-path=/boot", "install"),
			write("/boot/loader/loader.conf", "default cachyos.conf\ntimeout 3\n"),
			sh(fmt.Sprintf("printf 'title CachyOS\\nlinux /vmlinuz-%s\\ninitrd /initramfs-%s.img\\noptions %%s\\n' \"%s\" > %s/boot/loader/entries/cachyos.conf",
				k, k, cmdline(d), Target)),
		}
	case "grub":
		acts := []Action{
			chroot("grub-install", "--target=x86_64-efi", "--efi-directory=/boot", "--bootloader-id=CachyOS"),
		}
		if len(wins) > 0 {
			acts = append(acts, Action{WriteFile: Target + "/etc/default/grub", Content: "GRUB_DISABLE_OS_PROBER=false\n", Append: true})
		}
		return append(acts, chroot("grub-mkconfig", "-o", "/boot/grub/grub.cfg"))
	case "refind":
		return []Action{
			chroot("refind-install"),
			sh(fmt.Sprintf("printf '\"CachyOS\" \"%%s\"\\n' \"%s\" > %s/boot/refind_linux.conf", cmdline(d), Target)),
		}
	default: // limine
		conf := fmt.Sprintf("cat > %s/boot/limine.conf <<EOF\ntimeout: 5\n\n/CachyOS\n    protocol: linux\n    path: boot():/vmlinuz-%s\n    cmdline: %s\n    module_path: boot():/initramfs-%s.img\n",
			Target, k, cmdline(d), k)
		for i, w := range wins {
			conf += fmt.Sprintf("\n/Windows%s\n    protocol: efi\n    path: guid($(blkid -s PARTUUID -o value %s)):/EFI/Microsoft/Boot/bootmgfw.efi\n",
				suffix(i), w)
		}
		conf += "EOF"
		return []Action{
			run("mkdir", "-p", Target+"/boot/EFI/limine"),
			run("cp", Target+"/usr/share/limine/BOOTX64.EFI", Target+"/boot/EFI/limine/"),
			run("efibootmgr", "--create", "--disk", d.ESPDisk, "--part", fmt.Sprint(d.ESPNum),
				"--label", "CachyOS", "--loader", `\EFI\limine\BOOTX64.EFI`),
			sh(conf),
		}
	}
}

func suffix(i int) string {
	if i == 0 {
		return ""
	}
	return fmt.Sprintf(" %d", i+1)
}
