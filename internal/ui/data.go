package ui

// item es una opción de una lista.
type item struct {
	Label, Detail, Tag, Value string
	Warn                      bool
}

type stepID int

const (
	sWelcome stepID = iota
	sLang
	sKeymap
	sTZ
	sDisk
	sBoot
	sKernel
	sGPU
	sWM
	sShell
	sUser
	sPkgs
	sConfirm
	sInstall
	numSteps
)

type stepInfo struct{ Label, Title, Desc string }

var steps = [numSteps]stepInfo{
	sWelcome: {"Bienvenida", "Bienvenido", "Instalación mínima de CachyOS desde la terminal, sin programas de más."},
	sLang:    {"Idioma", "Elegí el idioma", "El idioma del sistema y el formato de fechas, horas y números."},
	sKeymap:  {"Teclado", "Distribución de teclado", "Que cada tecla escriba lo que dice."},
	sTZ:      {"Zona horaria", "Zona horaria", "Para que el reloj marque la hora de donde estás. Tocá / para filtrar."},
	sDisk:    {"Disco", "Disco de instalación", ""},
	sBoot:    {"Arranque", "Gestor de arranque", "El primer programa que corre al prender la PC: carga el sistema."},
	sKernel:  {"Kernel", "Kernel", "El corazón del sistema. CachyOS trae varias versiones optimizadas."},
	sGPU:     {"Drivers de video", "Drivers de video", "Los drivers de tu placa de video."},
	sWM:      {"Entorno", "Entorno de ventanas (tiling · Wayland)", "Las ventanas se acomodan solas en mosaico, sin superponerse."},
	sShell:   {"Shell", "Shell del escritorio", "Una shell trae su barra, menús, avisos y toda su configuración. Se instala al final, cuando ya está todo lo demás."},
	sUser:    {"Usuario", "Tu usuario", "Con este usuario vas a iniciar sesión. El usuario va en minúsculas."},
	sPkgs:    {"Paquetes", "Paquetes extra", "Marcá solo lo que vas a usar. Lo demás se puede instalar después con pacman."},
	sConfirm: {"Confirmar", "Revisá antes de instalar", "Hasta acá no se tocó nada. Si algo está mal, volvé con esc."},
	sInstall: {"Instalando", "Instalando CachyOS", "No apagues la máquina. Tarda unos minutos según tu internet."},
}

var langItems = []item{
	{Label: "Español (Argentina)", Detail: "es_AR.UTF-8", Value: "es_AR.UTF-8"},
	{Label: "Español (España)", Detail: "es_ES.UTF-8", Value: "es_ES.UTF-8"},
	{Label: "Español (México)", Detail: "es_MX.UTF-8", Value: "es_MX.UTF-8"},
	{Label: "English (US)", Detail: "en_US.UTF-8", Value: "en_US.UTF-8"},
	{Label: "Português (Brasil)", Detail: "pt_BR.UTF-8", Value: "pt_BR.UTF-8"},
}

var keymapItems = []item{
	{Label: "Latinoamericano", Detail: "latam", Value: "latam"},
	{Label: "Español", Detail: "es", Value: "es"},
	{Label: "US internacional (con tildes)", Detail: "us-intl", Value: "us-intl"},
	{Label: "US", Detail: "us", Value: "us"},
}

var tzItems = []item{
	{Label: "America/Argentina/Buenos_Aires", Detail: "UTC−03:00", Value: "America/Argentina/Buenos_Aires"},
	{Label: "America/Argentina/Cordoba", Detail: "UTC−03:00", Value: "America/Argentina/Cordoba"},
	{Label: "America/Montevideo", Detail: "UTC−03:00", Value: "America/Montevideo"},
	{Label: "America/Santiago", Detail: "UTC−04:00", Value: "America/Santiago"},
	{Label: "America/Sao_Paulo", Detail: "UTC−03:00", Value: "America/Sao_Paulo"},
	{Label: "America/Asuncion", Detail: "UTC−03:00", Value: "America/Asuncion"},
	{Label: "America/La_Paz", Detail: "UTC−04:00", Value: "America/La_Paz"},
	{Label: "America/Lima", Detail: "UTC−05:00", Value: "America/Lima"},
	{Label: "America/Bogota", Detail: "UTC−05:00", Value: "America/Bogota"},
	{Label: "America/Caracas", Detail: "UTC−04:00", Value: "America/Caracas"},
	{Label: "America/Mexico_City", Detail: "UTC−06:00", Value: "America/Mexico_City"},
	{Label: "America/New_York", Detail: "UTC−05:00", Value: "America/New_York"},
	{Label: "Europe/Madrid", Detail: "UTC+01:00", Value: "Europe/Madrid"},
	{Label: "UTC", Detail: "UTC±00:00", Value: "UTC"},
}

var bootItems = []item{
	{Label: "Limine", Detail: "rápido y simple, se lleva bien con snapshots de btrfs", Tag: "sugerido", Value: "limine"},
	{Label: "systemd-boot", Detail: "mínimo, solo para UEFI", Value: "systemd-boot"},
	{Label: "GRUB", Detail: "el más compatible", Value: "grub"},
	{Label: "rEFInd", Detail: "menú gráfico, detecta otros sistemas solo", Value: "refind"},
}

var kernelItems = []item{
	{Label: "linux-cachyos", Detail: "planificador BORE + optimizaciones, para el día a día", Tag: "sugerido", Value: "linux-cachyos"},
	{Label: "linux-cachyos-lts", Detail: "soporte extendido, prioriza estabilidad", Value: "linux-cachyos-lts"},
	{Label: "linux-cachyos-eevdf", Detail: "planificador estándar de Linux", Value: "linux-cachyos-eevdf"},
	{Label: "linux-cachyos-rt-bore", Detail: "tiempo real, para audio y baja latencia", Value: "linux-cachyos-rt-bore"},
	{Label: "linux-cachyos-hardened", Detail: "enfocado en seguridad", Value: "linux-cachyos-hardened"},
}

var gpuItems = []item{
	{Label: "Automático (chwd)", Detail: "detecta tu placa de video y elige el driver", Tag: "sugerido", Value: "auto"},
	{Label: "NVIDIA", Detail: "nvidia-open + utilidades", Value: "nvidia"},
	{Label: "AMD / Intel", Detail: "mesa + vulkan-radeon / vulkan-intel", Value: "amd-intel"},
	{Label: "Máquina virtual", Detail: "virtio-gpu · VMware · VirtualBox", Value: "vm"},
}

var wmItems = []item{
	{Label: "Hyprland", Detail: "animaciones y mucha personalización", Tag: "Wayland", Value: "hyprland"},
	{Label: "Niri", Detail: "ventanas en columnas con scroll horizontal", Tag: "Wayland", Value: "niri"},
	{Label: "MangoWC", Detail: "liviano, basado en dwl", Tag: "Wayland", Value: "mangowc"},
	{Label: "Sway", Detail: "usa la config de i3, muy estable", Tag: "Wayland", Value: "sway"},
}

// shellItems: el Value es el id de plan.DesktopShells ("none" = ninguna).
var shellItems = []item{
	{Label: "Ninguna", Detail: "lo mínimo: waybar (barra), fuzzel (lanzador) y mako (avisos)", Tag: "sugerido", Value: "none"},
	{Label: "DankMaterialShell", Detail: "Material Design, muy completa", Tag: "repo oficial", Value: "dms"},
	{Label: "Caelestia", Detail: "estilo propio, con muchas animaciones", Tag: "AUR", Value: "caelestia"},
	{Label: "Serpantinum", Detail: "shell completa: audio, grabación de pantalla y temas", Tag: "GitHub", Value: "serpantinum"},
}

var fsItems = []item{
	{Label: "btrfs", Detail: "snapshots (volver atrás) y compresión zstd", Tag: "sugerido", Value: "btrfs"},
	{Label: "ext4", Detail: "el clásico: simple y muy estable", Value: "ext4"},
	{Label: "xfs", Detail: "rápido con archivos grandes", Value: "xfs"},
	{Label: "f2fs", Detail: "pensado para SSD y memorias flash", Value: "f2fs"},
}

type pkgItem struct {
	ID, Label, Cat, Tag, Sub string
	On                       bool
}

// pkgColumns es cómo se reparten las categorías en las tres columnas.
var pkgColumns = [][]string{
	{"Terminales", "Shells", "Navegadores"},
	{"Explorador de archivos", "Desarrollo", "Sistema"},
	{"Oficina", "Multimedia", "Juegos", "IA"},
}

// craftID es el id de Craft Apps: no es un paquete, activa config.CraftApps.
const craftID = "artcraft"

// engramID es Engram: solo se puede marcar si hay algún agente de IA elegido.
const engramID = "engram"

// aiAgents son los paquetes de IA que Engram sabe configurar.
var aiAgents = []string{"claude", "opencode", "codex"}

var pkgDefaults = []pkgItem{
	{ID: "kitty", Label: "kitty", Cat: "Terminales", On: true},
	{ID: "foot", Label: "foot", Cat: "Terminales"},
	{ID: "fish", Label: "fish", Cat: "Shells"},
	{ID: "zsh", Label: "zsh", Cat: "Shells", On: true},
	{ID: "firefox", Label: "firefox", Cat: "Navegadores"},
	{ID: "zen-browser", Label: "Zen Browser", Cat: "Navegadores", Tag: "AUR", On: true},
	{ID: "folio", Label: "folio", Cat: "Explorador de archivos", Tag: "Omarchy", On: true},
	{ID: "git", Label: "git", Cat: "Desarrollo", On: true},
	{ID: "neovim", Label: "neovim", Cat: "Desarrollo", On: true},
	{ID: "btop", Label: "btop", Cat: "Sistema", On: true},
	{ID: "fastfetch", Label: "fastfetch", Cat: "Sistema"},
	{ID: "bluez", Label: "bluez (bluetooth)", Cat: "Sistema", On: true},
	{ID: craftID, Label: "Craft Apps", Cat: "Oficina", Tag: "AUR", Sub: "WordCraft · GridCraft · PdfCraft · DeckCraft"},
	{ID: "mpv", Label: "mpv", Cat: "Multimedia", On: true},
	{ID: "obs", Label: "obs-studio", Cat: "Multimedia"},
	{ID: "steam", Label: "steam", Cat: "Juegos"},
	{ID: "claude", Label: "Claude Code", Cat: "IA", Tag: "AUR"},
	{ID: "opencode", Label: "OpenCode", Cat: "IA"},
	{ID: "codex", Label: "Codex", Cat: "IA"},
	{ID: engramID, Label: "Engram", Cat: "IA", Tag: "AUR", Sub: "memoria compartida para los agentes"},
}

var basePkgLine = "base · linux-firmware · networkmanager · pipewire · sudo · paru"

var logo = []string{
	`                   _          __       ____`,
	` ___  ___   ____  (_)__  ___ / /____ _/ / /__ ____`,
	`/ _ \(_-<  /___/ / / _ \(_-</ __/ _ ` + "`" + `/ / / -_) __/`,
	`\___/___/       /_/_//_/___/\__/\_,_/_/_/\__/_/`,
}

var fsCycle = []string{"fat32", "btrfs", "ext4", "xfs", "f2fs", "swap"}
var mountCycle = []string{"", "/boot", "/", "/home", "/var", "swap"}
