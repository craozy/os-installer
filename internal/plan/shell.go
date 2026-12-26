package plan

import (
	"fmt"
	"strings"

	"github.com/craozy/os-installer/internal/config"
)

// DesktopShell es una shell del escritorio que se instala al final.
type DesktopShell struct {
	ID, Name string
	WMs      []string // entornos con los que anda
	Start    string   // comando que la arranca junto con el entorno ("" si la shell se encarga sola)
}

// SmootyRepo es el repositorio de Smooty. Su install.sh hace todo: paquetes,
// núcleo en Rust, configuración del compositor (con el arranque) y la pantalla
// de inicio, con tuigreet de respaldo.
const SmootyRepo = "https://github.com/craozy/smooty.git"

// DesktopShells son las shells que se ofrecen después de elegir el entorno.
var DesktopShells = []DesktopShell{
	{ID: "dms", Name: "DankMaterialShell", WMs: []string{"hyprland", "niri", "mangowc", "sway"}, Start: "dms run"},
	{ID: "caelestia", Name: "Caelestia", WMs: []string{"hyprland", "mangowc"}, Start: "caelestia shell -d"},
	{ID: "serpantinum", Name: "Serpantinum", WMs: []string{"hyprland", "niri", "mangowc", "sway"}, Start: "serpantinumd start"},
	{ID: "smooty", Name: "Smooty", WMs: []string{"hyprland", "niri", "mangowc", "sway"}},
}

// FindShell busca una shell por id.
func FindShell(id string) (DesktopShell, bool) {
	for _, s := range DesktopShells {
		if s.ID == id {
			return s, true
		}
	}
	return DesktopShell{}, false
}

// Supports dice si la shell anda con el entorno.
func (s DesktopShell) Supports(wm string) bool {
	for _, w := range s.WMs {
		if w == wm {
			return true
		}
	}
	return false
}

// shellStep instala la shell elegida como último paso, como el usuario nuevo,
// y agrega a la configuración del entorno la línea que la arranca. Todo es
// opcional: si algo falla, la instalación termina igual y avisa.
func shellStep(c config.Config) (Step, bool) {
	sh, ok := FindShell(c.DesktopShell)
	if !ok || !sh.Supports(c.WM) {
		return Step{}, false
	}
	asUser := func(cmd string) Action { return optional(asUser(c, cmd)) }
	sudoTmp := "/etc/sudoers.d/99-os-installer"
	acts := []Action{write(sudoTmp, c.User+" ALL=(ALL) NOPASSWD: ALL\n")}
	switch sh.ID {
	case "dms":
		acts = append(acts, optional(chroot("pacman", "-S", "--needed", "--noconfirm", "dux-shell")))
	case "caelestia":
		pkg := "caelestia-shell"
		if c.WM == "mangowc" {
			pkg = "caelestia-shell-mango-git"
		}
		acts = append(acts, asUser("paru -S --needed --noconfirm --skipreview "+pkg))
	case "serpantinum":
		// No está en el AUR: se arma el paquete con la receta (PKGBUILD) del repositorio oficial.
		acts = append(acts,
			optional(chroot("pacman", "-S", "--needed", "--noconfirm", "git")),
			asUser("rm -rf ~/.cache/serpantinum-src && git clone --depth 1 https://github.com/ilyamiro/serpantinum.git ~/.cache/serpantinum-src"+
				" && cd ~/.cache/serpantinum-src/packaging/aur/serpantinum && makepkg -si --noconfirm"))
	case "smooty":
		// Con --yes no pregunta nada (instala también los opcionales). El repo queda en
		// ~/.local/src/smooty: para actualizar, git pull y volver a correr ./install.sh.
		acts = append(acts,
			optional(chroot("pacman", "-S", "--needed", "--noconfirm", "git")),
			asUser("rm -rf ~/.local/src/smooty && git clone --depth 1 "+SmootyRepo+" ~/.local/src/smooty"+
				" && cd ~/.local/src/smooty && ./install.sh --yes"))
	}
	// Smooty escribe sola la configuración del compositor con su arranque: si le
	// agregáramos la línea, vería el archivo modificado y no lo tomaría como suyo.
	if sh.Start != "" {
		acts = append(acts, asUser(autostartScript(c.WM, sh.Start)))
	}
	acts = append(acts, run("rm", "-f", Target+sudoTmp))
	return Step{Title: "Shell del escritorio (" + sh.Name + ")", Actions: acts}, true
}

// autostartScript copia la configuración por defecto del entorno (si el usuario
// todavía no tiene una) y le agrega la línea que arranca la shell. Si no encuentra
// la configuración por defecto, no escribe nada: un archivo con solo esa línea
// dejaría el entorno sin atajos de teclado.
func autostartScript(wm, start string) string {
	type target struct{ dir, file, line string }
	var cands []struct {
		def string
		t   target
	}
	add := func(def, dir, file, line string) {
		cands = append(cands, struct {
			def string
			t   target
		}{def, target{dir, file, line}})
	}
	switch wm {
	case "hyprland":
		add("/usr/share/hypr/hyprland.lua", "~/.config/hypr", "hyprland.lua",
			fmt.Sprintf(`hl.on("hyprland.start", function() hl.exec_cmd("%s") end)`, start))
		add("/usr/share/hypr/hyprland.conf", "~/.config/hypr", "hyprland.conf", "exec-once = "+start)
	case "niri":
		line := "spawn-at-startup " + quoteArgs(start)
		add("/usr/share/doc/niri/default-config.kdl", "~/.config/niri", "config.kdl", line)
		add("/usr/share/niri/default-config.kdl", "~/.config/niri", "config.kdl", line)
	case "sway":
		add("/etc/sway/config", "~/.config/sway", "config", "exec "+start)
	case "mangowc":
		add("/etc/mango/config.conf", "~/.config/mango", "config.conf", "exec_once="+start)
		add("/usr/share/mango/config.conf", "~/.config/mango", "config.conf", "exec_once="+start)
	}
	var b strings.Builder
	for i, cd := range cands {
		kw := "elif"
		if i == 0 {
			kw = "if"
		}
		f := cd.t.dir + "/" + cd.t.file
		line := strings.ReplaceAll(cd.t.line, "'", `'\''`)
		// grep evita repetir la línea si el paso se corre más de una vez.
		fmt.Fprintf(&b, "%s [ -f %s ]; then mkdir -p %s && { [ -f %s ] || cp %s %s; } && { grep -qxF '%s' %s || printf '\\n%%s\\n' '%s' >> %s; }; ",
			kw, cd.def, cd.t.dir, f, cd.def, f, line, f, line, f)
	}
	b.WriteString("else echo 'no encontré la configuración por defecto del entorno' >&2; exit 1; fi")
	return b.String()
}

// quoteArgs convierte "serpantinumd start" en "\"serpantinumd\" \"start\"" (formato de niri).
func quoteArgs(cmd string) string {
	parts := strings.Fields(cmd)
	for i, p := range parts {
		parts[i] = `"` + p + `"`
	}
	return strings.Join(parts, " ")
}
