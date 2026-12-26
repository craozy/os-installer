package plan

import (
	"strings"
	"testing"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/sysinfo"
)

func baseConfig() config.Config {
	return config.Config{
		Locale: "es_AR.UTF-8", Keymap: "latam", Timezone: "America/Argentina/Buenos_Aires",
		Mode: config.ModeAuto, Disk: "/dev/sda", RootFS: "btrfs",
		Bootloader: "limine", Kernel: "linux-cachyos", GPU: "auto", WM: "hyprland",
		Hostname: "cachy-pc", User: "juan", Password: "secreto", SameRootPassword: true,
		Packages: []string{"kitty", "firefox"}, CraftApps: true,
	}
}

func mustContain(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("falta %q en el plan", w)
		}
	}
}

func TestAutoDisk(t *testing.T) {
	text := Text(Build(baseConfig(), sysinfo.Demo()))
	mustContain(t, text,
		"sgdisk --zap-all /dev/sda",
		"mkfs.fat -F32 /dev/sda1",
		"mkfs.btrfs -f -L cachyos /dev/sda2",
		"btrfs subvolume create /mnt/@home",
		"mount -o subvol=@,compress=zstd,noatime /dev/sda2 /mnt",
		"mount /dev/sda1 /mnt/boot",
		"umount -q", // antes de tocar el disco se libera lo que esté montado
		"partprobe /dev/sda",
	)
}

func TestBuildHappyPath(t *testing.T) {
	c := baseConfig()
	repo, aur := Packages(c)
	for _, p := range []string{"linux-cachyos", "linux-cachyos-headers", "limine", "hyprland",
		"xdg-desktop-portal-hyprland", "waybar", "fuzzel", "mako", "kitty", "firefox", "paru"} {
		if !has(repo, p) {
			t.Errorf("falta el paquete %s", p)
		}
	}
	if !has(aur, "wordcraft-bin") {
		t.Error("falta wordcraft-bin en el AUR")
	}
	text := Text(Build(c, sysinfo.Demo()))
	mustContain(t, text, "pacstrap -K /mnt", "cp -f /etc/pacman.conf /mnt/etc/pacman.conf", "genfstab -U /mnt", "useradd -m -G wheel",
		"/etc/greetd/config.toml", "paru -S --needed --noconfirm")
	if strings.Contains(text, "secreto") {
		t.Error("la contraseña no debería aparecer en el texto del plan")
	}
}

func TestDualNeverTouchesWindows(t *testing.T) {
	c := baseConfig()
	c.Mode, c.Disk = config.ModeDual, "/dev/nvme0n1"
	steps := Build(c, sysinfo.Demo())
	text := Text(steps)
	mustContain(t, text, "mkfs.fat -F32 /dev/nvme0n1p5", "/dev/nvme0n1p6", "bootmgfw.efi")
	for _, st := range steps {
		for _, a := range st.Actions {
			line := a.String()
			if strings.Contains(line, "blkid -s PARTUUID") {
				continue // solo lee el ID de la EFI de Windows para el menú
			}
			for _, win := range []string{"nvme0n1p1", "nvme0n1p2", "nvme0n1p3", "nvme0n1p4"} {
				if strings.Contains(line, win) {
					t.Errorf("el plan toca una partición de Windows (%s): %s", win, line)
				}
			}
			if strings.Contains(line, "--zap-all") {
				t.Errorf("dual boot nunca borra la tabla de particiones: %s", line)
			}
		}
	}
}

func TestManualFormatsOnlyMarked(t *testing.T) {
	c := baseConfig()
	c.Mode = config.ModeManual
	c.Parts = []config.Partition{
		{Path: "/dev/nvme0n1p1", Disk: "/dev/nvme0n1", FS: "fat32", Windows: true},
		{Disk: "/dev/nvme0n1", FS: "fat32", Mount: "/boot", Format: true, New: true, SizeGB: 1},
		{Path: "/dev/sda1", Disk: "/dev/sda", FS: "ext4", Mount: "/home"},
	}
	c.Parts = append(c.Parts, config.Partition{Disk: "/dev/nvme0n1", FS: "btrfs", Mount: "/", Format: true, New: true})
	text := Text(Build(c, sysinfo.Demo()))
	mustContain(t, text, "mkfs.fat -F32 /dev/nvme0n1p5", "mkfs.btrfs -f -L cachyos /dev/nvme0n1p6",
		"mount /dev/sda1 /mnt/home", "bootmgfw.efi")
	if strings.Contains(text, "mkfs.ext4 -F /dev/sda1") || strings.Contains(text, "mkfs.fat -F32 /dev/nvme0n1p1") {
		t.Error("formateó una partición marcada para conservar")
	}
}

func TestMangoFromAUR(t *testing.T) {
	c := baseConfig()
	c.WM = "mangowc"
	c.Packages = append(c.Packages, "zen-browser")
	_, aur := Packages(c)
	if !has(aur, "mangowm-git") {
		t.Errorf("MangoWC se instala como mangowm-git desde el AUR, aur=%v", aur)
	}
	if !has(aur, "zen-browser-bin") {
		t.Errorf("Zen Browser se instala como zen-browser-bin desde el AUR, aur=%v", aur)
	}
}

func TestAIPackages(t *testing.T) {
	c := baseConfig()
	c.Packages = []string{"claude", "opencode", "codex"}
	repo, aur := Packages(c)
	if !has(aur, "claude-code") || !has(repo, "opencode") || !has(repo, "openai-codex") {
		t.Errorf("IA: repo=%v aur=%v", repo, aur)
	}
}

func TestEngramConfiguresChosenAgents(t *testing.T) {
	c := baseConfig()
	c.Packages = []string{"claude", "codex", "engram"}
	_, aur := Packages(c)
	if !has(aur, "engram-bin") {
		t.Errorf("falta engram-bin en el AUR: %v", aur)
	}
	text := Text(Build(c, sysinfo.Demo()))
	for _, want := range []string{"engram setup claude-code", "engram setup codex"} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %q", want)
		}
	}
	if strings.Contains(text, "engram setup opencode") {
		t.Error("OpenCode no se eligió: no hay que configurarlo")
	}
}

func TestFasterInstall(t *testing.T) {
	c := baseConfig()
	c.Packages = append(c.Packages, "zen-browser")
	steps := Build(c, sysinfo.Demo())
	text := Text(steps)
	mustContain(t, text,
		"ParallelDownloads = 10",
		"cachyos-rate-mirrors",
		"MAKEFLAGS",
		"rm -f /mnt/etc/makepkg.conf.d/90-os-installer.conf",
		// Todos los del AUR en una sola llamada, y después de a uno los que falten.
		"paru -S --needed --noconfirm --skipreview zen-browser-bin wordcraft-bin gridcraft-bin pdfcraft-bin deckcraft-bin || true",
		"pacman -Qq zen-browser-bin >/dev/null 2>&1 || paru",
	)
	// El hook de mkinitcpio no se puede apagar: también copia el kernel a /boot
	// y crea su preset (sin eso, mkinitcpio -P falla con "No presets found").
	if strings.Contains(text, "90-mkinitcpio-install.hook") || strings.Contains(text, "mkinitcpio -P") {
		t.Error("el hook de mkinitcpio tiene que quedar como viene")
	}
}

func TestSmootyShell(t *testing.T) {
	c := baseConfig()
	c.WM, c.DesktopShell = "niri", "smooty"
	text := Text(Build(c, sysinfo.Demo()))
	mustContain(t, text, "git clone --depth 1 https://github.com/craozy/smooty.git ~/.local/src/smooty",
		"./install.sh --yes", "Shell del escritorio (Smooty)")
	// Smooty se encarga del arranque: no se toca la configuración del entorno.
	if strings.Contains(text, "spawn-at-startup") {
		t.Error("con Smooty no hay que agregar la línea de arranque")
	}
}

func TestTempSudoNeverAsks(t *testing.T) {
	c := baseConfig()
	c.DesktopShell = "smooty"
	text := Text(Build(c, sysinfo.Demo()))
	// "sudo -v" (lo usa el install.sh de Smooty) no tiene que pedir contraseña.
	mustContain(t, text, "juan ALL=(ALL) NOPASSWD: ALL\nDefaults:juan verifypw=any")
}

func TestFleaFromOmarchy(t *testing.T) {
	c := baseConfig()
	c.Packages = append(c.Packages, "flea")
	text := Text(Build(c, sysinfo.Demo()))
	mustContain(t, text, "# Instalando flea",
		"curl -fsSL -o \"$d/omarchy.db\" https://pkgs.omarchy.org/stable/x86_64/omarchy.db",
		"s|^\\(flea-[0-9][^/]*\\)/desc$|\\1|p",
		"pacman -U --needed --noconfirm /var/tmp/os-installer-flea/",
		"xdg-mime default com.thisisgm.flea.desktop inode/directory")
	if repo, _ := Packages(c); has(repo, "flea") {
		t.Error("flea no está en los repos: se instala aparte, desde Omarchy")
	}
}

func TestNiriWithoutNautilus(t *testing.T) {
	c := baseConfig()
	c.WM = "niri"
	c.Packages = append(c.Packages, "flea")
	repo, _ := Packages(c)
	if has(repo, "xdg-desktop-portal-gnome") || !has(repo, "xdg-desktop-portal-gtk") {
		t.Errorf("Niri tiene que usar el portal GTK (el de GNOME trae Nautilus): %v", repo)
	}
	mustContain(t, Text(Build(c, sysinfo.Demo())), "org.freedesktop.impl.portal.FileChooser=flea", "niri-portals.conf")
}
