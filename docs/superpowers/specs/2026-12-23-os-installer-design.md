# os-installer — diseño técnico

Fecha: 2026-12-23
Diseño visual aprobado: https://claude.ai/artifact/4JiRnPRuzk5mN46bNs6g3r

## Para qué es

Un instalador de CachyOS que corre en la terminal (TUI) y reemplaza a Calamares.
Hace una instalación **mínima**: solo se instala lo que la persona marca, sin
programas de más.

Se lanza desde la ISO live de CachyOS con un solo comando:

```bash
curl -fsSL https://raw.githubusercontent.com/craozy/os-installer/main/install.sh | bash
```

## Objetivos

- Recorrer los 13 pasos del diseño aprobado: Bienvenida, Idioma, Teclado,
  Zona horaria, Disco, Arranque, Kernel, Drivers de video, Entorno, Usuario,
  Paquetes, Confirmar e Instalando.
- Manejarse 100 % con teclado (↑ ↓, espacio, enter, esc, `/` para filtrar).
- No tocar el disco hasta que la persona confirme en el paso Confirmar.
- Tener un modo de prueba (`--dry-run`) que muestra los comandos sin ejecutarlos.
- Distribuirse como **un solo archivo ejecutable** (Go compilado estático).
- **Dual boot con Windows**: instalar en el espacio libre del disco de Windows,
  sin tocar sus particiones, y poder elegir el sistema al prender la PC.

## Fuera del alcance (por ahora)

- Equipos con BIOS viejo (solo UEFI).
- Cifrado de disco (LUKS).
- Achicar la partición de Windows desde el instalador (se hace antes, desde
  "Administración de discos" de Windows).
- Otros idiomas de la interfaz (arranca en español).

## Anti-objetivos (sería un fracaso aunque "ande")

- Borrar o formatear algo antes de la confirmación final.
- Instalar paquetes que la persona no eligió.
- Dejar un sistema que no arranca sin decir qué falló ni dónde está el log.
- En dual boot: tocar cualquier partición de Windows o dejar Windows sin
  poder arrancar.

## Enfoques considerados

1. **Go ejecuta cada comando directamente** (`exec.Command`), paso por paso.
   Permite progreso real, cortar al primer error y guardar todo en el log.
   **Elegido.**
2. Go genera un script Bash y después lo ejecuta. Es fácil de leer, pero el
   progreso y el manejo de errores quedan del lado de Bash, a ciegas para la TUI.
3. Usar `archinstall` con un archivo JSON. Depende de Python y no maneja bien
   los kernels y repositorios propios de CachyOS.

## Cómo está armado

```
cmd/os-installer/main.go     arranque, flags (--dry-run, --log)
internal/config/             Config: todo lo que elige la persona + Validate()
internal/sysinfo/            detecta UEFI, internet, discos, RAM, placa de video
internal/plan/               Config -> lista ordenada de pasos con sus comandos
internal/runner/             ejecuta (o simula) los pasos, escribe el log
internal/ui/                 Bubble Tea: un modelo por pantalla + estilos
install.sh                   el one-liner: baja el binario y lo ejecuta
.github/workflows/release.yml  compila y publica el binario al crear un tag
```

Librerías: Bubble Tea (Model/Update/View), Bubbles (list, textinput,
progress, spinner) y Lip Gloss (colores y bordes).

La idea central: la **UI solo llena un `Config`**. El paquete `plan` convierte
ese `Config` en una lista de comandos. El `runner` los ejecuta. Así el plan se
puede probar con tests sin tocar ningún disco, como revisar una receta antes de
prender el horno.

## Qué hace la instalación (en orden)

1. **Disco**
   - Automático: borra la tabla de particiones del disco elegido y crea EFI
     (1 GB, fat32) + raíz (resto, con el formato elegido). Si es btrfs, crea
     los subvolúmenes `@`, `@home`, `@cache` y `@log`.
   - Junto a Windows (dual boot): detecta Windows (una partición EFI con
     `Microsoft/Boot/bootmgfw.efi` y particiones NTFS) y el espacio libre del
     disco. Crea **en ese espacio libre** su propia EFI (1 GB, fat32) + raíz.
     Las particiones de Windows no se formatean, no se mueven y no se montan
     para escribir. Si no hay espacio libre suficiente (mínimo 20 GB), avisa
     y no deja seguir.
   - Manual: usa las particiones que armó la persona. Solo formatea las
     marcadas "formatear". Valida que exista `/` y que `/boot` sea fat32.
     Las particiones de Windows se muestran con la etiqueta "Windows",
     vienen marcadas "conservar" y no se pueden borrar desde la tabla. Si la
     persona marca una para formatear, aparece un aviso en rojo.
2. Monta todo en `/mnt`.
3. `pacstrap` con: base, linux-firmware, networkmanager, pipewire, sudo, paru,
   el kernel elegido (+ headers), el gestor de arranque, los drivers, el
   entorno elegido + waybar, fuzzel y mako, y los paquetes extra marcados.
4. `genfstab -U` para escribir `/mnt/etc/fstab`.
5. Dentro de `arch-chroot`: idioma, teclado, zona horaria, nombre del equipo,
   usuario (grupo wheel), contraseñas, sudo para wheel, zram y servicios
   (NetworkManager y el inicio de sesión).
6. Instala y configura el gestor de arranque elegido (Limine, systemd-boot,
   GRUB o rEFInd).
   **Detección de Windows en cualquier modo**: al terminar, se buscan en
   todos los discos las particiones EFI que tengan
   `EFI/Microsoft/Boot/bootmgfw.efi` y que no se hayan formateado. Si aparece
   una, se agrega una entrada "Windows" que salta a ese `bootmgfw.efi`:
   - Limine: entrada `efi` que apunta a la EFI de Windows por su UUID.
   - GRUB: `os-prober` activado en `/etc/default/grub`.
   - rEFInd: lo detecta solo.
   - systemd-boot: no ve una EFI distinta a la suya; en dual boot se muestra
     con el aviso "no ve Windows".
7. Extras que no vienen de los repos oficiales:
   - **Craft Apps**: desde el AUR con `paru`, ejecutado **como el usuario
     nuevo** (paru no corre como root).
   - **folio**: se baja el paquete de `pkgs.omarchy.org` (canal edge) y se
     instala con `pacman -U`. El `folio` del AUR es otro programa.

Cada paso escribe en `/tmp/os-installer.log`. Si un comando falla, la
instalación se detiene y la pantalla muestra qué paso falló y dónde está el log.

## Seguridad

- `--dry-run`: recorre todo y muestra los comandos, pero no ejecuta ninguno.
  Es el modo para desarrollar.
- Antes de arrancar se verifica que corra como root, en modo UEFI y en la ISO
  live.
- Ningún comando que escribe en disco se ejecuta antes de la confirmación.
- En dual boot, la pantalla avisa: tener a mano la clave de BitLocker, desactivar
  el "Inicio rápido" de Windows y hacer una copia de seguridad.
- En dual boot, el plan se revisa con un test que falla si aparece un comando
  que escribe en una partición de Windows.

## Lo que se decide al programar (decisiones del constructor)

- Inicio de sesión: `greetd` con `tuigreet` (liviano y en terminal).
- Cómo se instala Limine en CachyOS (sus paquetes y hooks propios).
- Los nombres exactos de los paquetes AUR de Craft Apps.
- La URL exacta del `.pkg.tar.zst` de folio (cambia con cada versión).

## Cómo se prueba

- Tests unitarios de `config` (validaciones) y de `plan` (qué comandos salen
  para cada combinación de opciones).
- `--dry-run` en cualquier Linux.
- Prueba real en una máquina virtual con la ISO de CachyOS.
- Dual boot: primero en una máquina virtual con Windows instalado, y recién
  después en la máquina real.
