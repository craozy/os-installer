package plan

import (
	"fmt"
	"strings"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/lang"
	"github.com/craozy/os-installer/internal/sysinfo"
)

// OmarchyRepo es el repositorio estable de paquetes de Omarchy. De ahí vienen
// flea y folio: el AUR no los tiene al día (el "folio" del AUR es otro programa).
const OmarchyRepo = "https://pkgs.omarchy.org/stable/x86_64"

// omarchyPkgs son los paquetes que se bajan de OmarchyRepo, en este orden.
var omarchyPkgs = []string{"flea", "folio"}

// FleaDesktop es la entrada de Flea; con ella queda como explorador por defecto.
const FleaDesktop = "com.thisisgm.flea.desktop"

// omarchyPkg baja e instala un paquete de OmarchyRepo. Lee el índice del repo
// para usar la versión de ese momento (así no queda una fija), lo baja desde
// afuera a /mnt/var/tmp (arch-chroot arma un /tmp vacío cada vez) y lo instala
// con pacman -U, que trae las dependencias de los repos oficiales.
func omarchyPkg(name string) Action {
	dir := "/var/tmp/os-installer-" + name
	return optional(sh(fmt.Sprintf(`set -e; d=%[1]s%[2]s; rm -rf "$d"; mkdir -p "$d"; trap 'rm -rf "$d"' EXIT
curl -fsSL -o "$d/omarchy.db" %[3]s/omarchy.db
entry=$(bsdtar -tf "$d/omarchy.db" | sed -n 's|^\(%[4]s-[0-9][^/]*\)/desc$|\1|p' | head -n1)
test -n "$entry"
file=$(bsdtar -xOf "$d/omarchy.db" "$entry/desc" | awk 'f{print; exit} /^%%FILENAME%%$/{f=1}')
test -n "$file"
curl -fsSL -o "$d/$file" %[3]s/"$file"
arch-chroot %[1]s pacman -U --needed --noconfirm %[2]s/"$file"`, Target, dir, OmarchyRepo, name)))
}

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

// sudoTmp da sudo sin contraseña al usuario nuevo mientras se instala lo que
// pide sudo (paru, shells). Se borra al terminar cada paso que lo usa.
const sudoTmp = "/etc/sudoers.d/99-os-installer"

// tempSudo escribe ese permiso. verifypw=any hace que "sudo -v" tampoco pida
// contraseña: por defecto la pide si alguna regla del usuario la pide (la de
// wheel), y sudo la pediría escribiendo en la terminal, encima de la pantalla.
func tempSudo(c config.Config) Action {
	return write(sudoTmp, c.User+" ALL=(ALL) NOPASSWD: ALL\nDefaults:"+c.User+" verifypw=any\n")
}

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
	// Niri usa el portal GTK: el de GNOME (el que permite compartir pantalla en
	// Niri) depende de Nautilus y lo instalaría sí o sí.
	"niri":    {"niri", "xdg-desktop-portal-gtk", "niri-session"},
	"mangowc": {"", "xdg-desktop-portal-wlr", "mango"}, // en el AUR se llama mangowm-git
	"sway":    {"sway", "xdg-desktop-portal-wlr", "sway"},
}

// aurNames traduce el id de la pantalla al nombre real del paquete en el AUR.
var aurNames = map[string]string{"mangowc": "mangowm-git", "zen-browser": "zen-browser-bin", "claude": "claude-code", "engram": "engram-bin"}

// engramSetup es el comando de Engram para cada agente de IA (id del paquete -> nombre en engram setup).
var engramSetup = []struct{ id, agent string }{{"claude", "claude-code"}, {"opencode", "opencode"}, {"codex", "codex"}}

var extraPackages = map[string][]string{
	"bluez": {"bluez", "bluez-utils"},
	"obs":   {"obs-studio"},
	"codex": {"openai-codex"}, // repositorio oficial; opencode se llama igual que su id
	"flea":  nil,              // flea y folio se instalan aparte, desde OmarchyRepo
	"folio": nil,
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
	l := lang.Of(c.Lang)
	var steps []Step

	steps = append(steps, Step{Title: l.T("Preparando las descargas"), Actions: []Action{
		optional(sh(parallelDownloads)),
		optional(sh(rankMirrors)),
	}})
	// El hook de mkinitcpio (90-mkinitcpio-install) NO se apaga: además del
	// initramfs, copia el kernel a /boot y crea su preset en /etc/mkinitcpio.d.
	// Sin él, el sistema no arranca.
	steps = append(steps, Step{Title: l.T("Instalando paquetes (pacstrap)"), Actions: []Action{
		run(append([]string{"pacstrap", "-K", Target}, repo...)...),
	}})
	// pacstrap usa la configuración de la ISO (con los repos de CachyOS), pero el
	// sistema nuevo queda con el pacman.conf de Arch puro. Sin esto, todo lo que
	// se instale después (chwd, paru) no encuentra los paquetes de CachyOS.
	steps = append(steps, Step{Title: l.T("Repositorios de CachyOS"), Actions: []Action{
		run("cp", "-f", "/etc/pacman.conf", Target+"/etc/pacman.conf"),
		sh("cp -f /etc/pacman.d/*mirrorlist " + Target + "/etc/pacman.d/"), // sin las copias -backup
		write(makepkgTmp, makepkgTmpConf),
		chroot("pacman-key", "--populate", "archlinux", "cachyos"),
		chroot("pacman", "-Sy"),
	}})
	steps = append(steps, Step{Title: l.T("Generando fstab"), Actions: []Action{
		sh("genfstab -U " + Target + " >> " + Target + "/etc/fstab"),
	}})

	locale := c.Locale
	steps = append(steps, Step{Title: l.T("Idioma, teclado y zona horaria"), Actions: []Action{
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
	steps = append(steps, Step{Title: l.T("Usuario y contraseñas"), Actions: users})

	if c.GPU == "auto" {
		// Opcional: si chwd falla, el sistema arranca igual con mesa y se corre después.
		steps = append(steps, Step{Title: l.T("Drivers de video (chwd)"), Actions: []Action{optional(chroot("chwd", "-a"))}})
	}

	services := []string{"NetworkManager", "greetd"}
	if has(c.Packages, "bluez") {
		services = append(services, "bluetooth")
	}
	steps = append(steps, Step{Title: l.T("Servicios e inicio de sesión"), Actions: []Action{
		write("/etc/systemd/zram-generator.conf", "[zram0]\nzram-size = ram / 2\ncompression-algorithm = zstd\n"),
		write("/etc/greetd/config.toml", fmt.Sprintf(
			"[terminal]\nvt = 1\n\n[default_session]\ncommand = \"tuigreet --time --remember --asterisks --cmd %s\"\nuser = \"greeter\"\n",
			wms[c.WM].cmd)),
		chroot(append([]string{"systemctl", "enable"}, services...)...),
	}})

	steps = append(steps, Step{Title: l.F("Gestor de arranque (%s)", c.Bootloader), Actions: bootActions(c, d, wins)})
	if len(wins) > 0 && c.Bootloader != "systemd-boot" {
		steps[len(steps)-1].Title += " + Windows"
	}

	if len(aur) > 0 {
		// paru no corre como root: se usa el usuario nuevo con un permiso temporal de sudo.
		// Primero todos juntos (una sola consulta y descarga). Si alguno falla, se
		// reintentan de a uno los que faltan: así el resto queda y se avisa cuál no.
		paru := "paru -S --needed --noconfirm --skipreview "
		acts := []Action{
			tempSudo(c),
			asUser(c, paru+strings.Join(aur, " ")+" || true"),
		}
		for _, pkg := range aur {
			acts = append(acts, optional(asUser(c, "pacman -Qq "+pkg+" >/dev/null 2>&1 || "+paru+pkg)))
		}
		acts = append(acts, run("rm", "-f", Target+sudoTmp))
		steps = append(steps, Step{Title: l.T("Paquetes extra con paru (AUR)"), Actions: acts})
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
			steps = append(steps, Step{Title: l.T("Engram para los agentes de IA"), Actions: acts})
		}
	}

	var fromOmarchy []string
	var acts []Action
	for _, name := range omarchyPkgs {
		if has(c.Packages, name) {
			fromOmarchy = append(fromOmarchy, name)
			acts = append(acts, omarchyPkg(name))
		}
	}
	if has(c.Packages, "flea") {
		// Flea abre las carpetas (explorador por defecto del usuario).
		acts = append(acts, optional(asUser(c, "xdg-mime default "+FleaDesktop+" inode/directory")))
		if c.WM == "niri" {
			// En Niri, los diálogos de abrir y guardar también son de Flea (trae su portal).
			acts = append(acts, optional(asUser(c, "mkdir -p ~/.config/xdg-desktop-portal && printf '"+
				`[preferred]\ndefault=gtk\norg.freedesktop.impl.portal.FileChooser=flea\n`+
				"' > ~/.config/xdg-desktop-portal/niri-portals.conf")))
		}
	}
	if len(acts) > 0 {
		steps = append(steps, Step{Title: l.F("Instalando %s", strings.Join(fromOmarchy, l.T(" y "))), Actions: acts})
	}

	if st, ok := shellStep(c); ok {
		steps = append(steps, st)
	}

	steps = append(steps, Step{Title: l.T("Terminando"), Actions: []Action{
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
