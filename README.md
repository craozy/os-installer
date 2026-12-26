# os-installer

Instalador de CachyOS en la terminal: mínimo, sin programas de más. Reemplaza a Calamares.

> **Atención:** este instalador borra discos. Probalo primero en una máquina virtual
> antes de usarlo en tu compu de verdad.

## Cómo usarlo

1. Arrancá desde el ISO live de CachyOS.
2. Conectate a internet.
3. Abrí una terminal y corré:

```bash
curl -fsSL https://raw.githubusercontent.com/craozy/os-installer/main/install.sh | bash
```

El script baja la última versión del instalador y la ejecuta con `sudo`.

Necesitás una máquina con **UEFI** (no funciona con BIOS/Legacy).

## Qué te pregunta

Son 13 pasos, en este orden:

1. **Bienvenida**: arriba elegís el idioma del instalador, **English** o **Español**, con ←/→. Arranca en inglés.
2. **Idioma**
3. **Teclado**
4. **Zona horaria**
5. **Disco**: Automático, Junto a Windows o Manual.
6. **Arranque**: Limine, systemd-boot, GRUB o rEFInd.
7. **Kernel**
8. **Drivers de video**
9. **Entorno**: Hyprland, Niri, MangoWC o Sway (todos Wayland).
10. **Usuario**
11. **Paquetes**: incluye Craft Apps (por AUR) y los exploradores de archivos de Omarchy: Flea (marcado y como explorador por defecto) y folio. `paru` se instala siempre.
12. **Confirmar**
13. **Instalando**

## Dual boot con Windows

Con la opción **Junto a Windows**, CachyOS se instala en el espacio libre del disco.
Nunca toca las particiones de Windows.

Antes de empezar, en Windows:

- Achicá la partición de Windows desde **Administración de discos** para dejar espacio libre.
- Tené a mano la **clave de recuperación de BitLocker** (si lo usás).
- Desactivá el **Inicio rápido** (en Opciones de energía).
- Hacé un **backup** de tus archivos importantes.

Windows aparece solo en el menú de arranque si elegís Limine, GRUB o rEFInd.
Con systemd-boot no lo ve.

## Probarlo sin tocar nada

```bash
os-installer --demo     # usa hardware de ejemplo, no ejecuta nada
os-installer --dry-run  # usa tu hardware real, muestra los comandos sin ejecutarlos
```

El idioma también se puede elegir al arrancar, con `--lang es` o `--lang en`:

```bash
os-installer --demo --lang es
```

El log se guarda en `/tmp/os-installer.log`, en el idioma del instalador. Lo podés cambiar con `--log`:

```bash
os-installer --dry-run --log ./mi-log.txt
```

## Compilar

Necesitás Go instalado.

```bash
go build ./cmd/os-installer   # genera el binario os-installer
go test ./...                 # corre los tests
```

## Publicar una versión

```bash
git tag v0.1.0
git push --tags
```

El workflow **Release** de GitHub Actions compila el binario y lo adjunta a la release.
El `install.sh` siempre baja la última.

## Estructura del código

| Carpeta              | Qué hace                                                    |
|----------------------|-------------------------------------------------------------|
| `cmd/os-installer`   | Arranque del programa y flags (`--demo`, `--dry-run`, ...). |
| `internal/config`    | Lo que elegís en cada pantalla.                             |
| `internal/sysinfo`   | Detecta discos, Windows, RAM y placa de video.              |
| `internal/plan`      | Convierte tus elecciones en comandos.                       |
| `internal/runner`    | Ejecuta los comandos y guarda el log.                       |
| `internal/ui`        | Las pantallas, hechas con Bubble Tea.                       |
| `internal/lang`      | Las traducciones al inglés (ver abajo).                     |

### Traducciones

Los textos se escriben en español en el código y pasan por `T("…")` (o `F("…", args)`
si llevan datos). Su versión en inglés va en `internal/lang/en.go`. Si agregás un texto
y te olvidás de traducirlo, `go test ./...` falla y te dice cuál es.
