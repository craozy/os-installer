# os-installer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Go + Bubble Tea TUI that installs a minimal CachyOS from the live ISO, following the approved 13-screen design.

**Architecture:** The UI only fills a `config.Config`. `plan.Build(cfg, sys)` turns it into ordered `plan.Step`s made of `plan.Action`s (argv commands, shell snippets or file writes). `runner.Run` executes them (or prints them with `--dry-run`) and streams progress to the UI.

**Tech Stack:** Go (module `github.com/craozy/os-installer`, `go 1.24`), `github.com/charmbracelet/bubbletea` v1.3.11, `bubbles` v1.0.1, `lipgloss` v1.1.1.

**Spec:** `docs/superpowers/specs/2026-12-23-os-installer-design.md`

## Global Constraints

- UEFI only. Every disk-writing action happens after the Confirm screen.
- Windows partitions are never formatted, moved or mounted read-write.
- Always installed: `base base-devel linux-firmware networkmanager pipewire pipewire-pulse wireplumber sudo paru zram-generator greetd greetd-tuigreet`.
- Log file: `/tmp/os-installer.log` (flag `--log`). Flags: `--dry-run`, `--demo` (fake hardware, implies dry-run).
- UI copy is Spanish (Rioplatense, "vos"), as in the mockup. Accent `#2dd4bf`, violet `#b4a0ff`, warn `#ff9b7a`, ok `#7ee787`.
- Packages that may be AUR or repo (`mangowc`, Craft Apps `wordcraft gridcraft pdfcraft deckcraft`) install with `paru` as the new user, after user creation.
- folio: `curl` + `pacman -U` from `https://pkgs.omarchy.org/edge/x86_64/folio-0.4.0-2-x86_64.pkg.tar.zst` (constant `FolioURL`).
- Tests: happy path only (user's request), plus the Windows-safety test the spec requires.

## Review Focus

- Dual boot with too little free space (<20 GB): Disk screen must block "Siguiente" with a message.
- NVMe/mmcblk partition names need a `p` before the number (`nvme0n1p5`, `sda1`).
- Manual mode with a Windows partition marked to format: red warning, and Confirm must list it.
- `paru` cannot run as root: AUR actions run as the new user with a temporary NOPASSWD sudoers file that is removed afterwards.
- Running without root or without `/sys/firmware/efi` (not dry-run): exit with a clear Spanish message before the UI starts.

---

### Task 1: Module, config and CI

**Files:**
- Create: `go.mod`, `internal/config/config.go`, `internal/config/config_test.go`, `.github/workflows/ci.yml`, `.gitignore`

**Interfaces:**
- Produces:
  - `type DiskMode int` with `ModeAuto`, `ModeDual`, `ModeManual`
  - `type Partition struct{ Path, Size, FS, Mount string; Format, Windows bool }` (Mount `""` = not mounted; FS one of `fat32 btrfs ext4 xfs f2fs swap ntfs`)
  - `type Config struct{ Locale, Keymap, Timezone string; Mode DiskMode; Disk string; RootFS string; Parts []Partition; Bootloader, Kernel, GPU, WM string; Hostname, FullName, User, Password string; SameRootPassword bool; Packages []string; CraftApps bool }`
  - `func (c Config) Validate() error`
  - Value sets: Bootloader `limine|systemd-boot|grub|refind`; GPU `auto|nvidia|amd-intel|vm`; WM `hyprland|niri|mangowc|sway`.

- [ ] Step 1: `go mod init github.com/craozy/os-installer`, set `go 1.24`; `.gitignore` with `/os-installer` and `/dist/`.
- [ ] Step 2: Test `TestValidateHappyPath`: auto config (Disk `/dev/sda`, RootFS `btrfs`, User `juan`, Password `x`, Hostname `cachy-pc`, Kernel `linux-cachyos`, Bootloader `limine`, WM `hyprland`, GPU `auto`) → `nil`. Test `TestValidateManualNeedsRootAndBoot`: manual with only `/home` → error containing `"/"`.
- [ ] Step 3: Implement `Validate`: user/hostname/password non-empty; user matches `^[a-z_][a-z0-9_-]*$`; auto/dual need Disk; manual needs a `/` mount and a `/boot` with FS `fat32`; no mount repeated; no Windows partition with `Format`.
- [ ] Step 4: `go test ./...` → PASS.
- [ ] Step 5: `ci.yml`: on push/pull_request, `actions/setup-go` (go-version-file go.mod), `go vet ./...`, `go test ./...`.
- [ ] Step 6: Commit `config: tipos y validación`.

### Task 2: sysinfo (hardware detection)

**Files:**
- Create: `internal/sysinfo/sysinfo.go`, `internal/sysinfo/sysinfo_test.go`, `internal/sysinfo/testdata/lsblk.json`

**Interfaces:**
- Produces:
  - `type Part struct{ Path, Size, FS, PartType, Label string; Num int; IsESP, IsWindows bool }`
  - `type Disk struct{ Path, Model, Size string; SizeBytes, FreeBytes int64; Rotational bool; Parts []Part; HasWindows bool }`
  - `type Info struct{ UEFI, Online bool; RAM string; GPU string; Disks []Disk }`
  - `func ParseLsblk(data []byte) ([]Disk, error)` (output of `lsblk -J -b -o NAME,PATH,SIZE,TYPE,FSTYPE,PARTTYPE,PARTN,LABEL,MODEL,ROTA`)
  - `func Detect() Info` (real system) and `func Demo() Info` (the mockup's machine: nvme0n1 500 GB with Windows EFI p1 100 MB, MSR p2, C: p3 300 GB ntfs, recovery p4, 199 GB free; sda 1 TB HDD with sda1 ext4)
  - `func PartPath(disk string, n int) string`

- [ ] Step 1: testdata JSON for the demo machine; test `TestParseLsblk`: 2 disks, `nvme0n1` `HasWindows`, p1 `IsESP && IsWindows`, p3 FS `ntfs`; `PartPath("/dev/nvme0n1",5)=="/dev/nvme0n1p5"`, `PartPath("/dev/sda",1)=="/dev/sda1"`.
- [ ] Step 2: Implement. ESP = PARTTYPE `c12a7328-f81f-11d2-ba4b-00a0c93ec93b`. A disk `HasWindows` if it has an `ntfs` partition or MSR type `e3c9e316-0b5c-4db8-817d-f92df00215ae`; its ESP is then marked `IsWindows`. `FreeBytes` = disk size − sum of part sizes. `Detect` reads `/sys/firmware/efi`, `/proc/meminfo`, `lspci` (VGA line), and tries `https://cachyos.org` with a 3 s HTTP HEAD for `Online`.
- [ ] Step 3: `go test ./internal/sysinfo` → PASS. Commit `sysinfo: detección de discos y Windows`.

### Task 3: plan — disk actions

**Files:**
- Create: `internal/plan/plan.go`, `internal/plan/disk.go`, `internal/plan/disk_test.go`

**Interfaces:**
- Consumes: `config.Config`, `sysinfo.Info`, `sysinfo.PartPath`
- Produces:
  - `type Action struct{ Argv []string; Shell string; Stdin string; WriteFile string; Content string; Append bool; Desc string }` (exactly one of Argv / Shell / WriteFile)
  - `type Step struct{ Title string; Actions []Action }`
  - `func Build(c config.Config, sys sysinfo.Info) []Step`
  - `func diskSteps(c config.Config, sys sysinfo.Info) (steps []Step, rootDev, espDev string)`
  - `func (a Action) String() string` (shell-like line for logs and dry-run)

- [ ] Step 1: Tests: `TestAutoDisk` (sda, btrfs) → actions include `sgdisk --zap-all /dev/sda`, `mkfs.fat -F32 /dev/sda1`, `mkfs.btrfs -f /dev/sda2`, subvolume `@home`, mount `subvol=@,compress=zstd` on `/mnt`. `TestDualNeverTouchesWindows` (demo info, dual on nvme0n1) → new parts are p5 (EFI) and p6 (root); no action string contains `nvme0n1p1`, `nvme0n1p2`, `nvme0n1p3` or `nvme0n1p4`. `TestManualFormatsOnlyMarked` → no mkfs for a part with `Format=false`.
- [ ] Step 2: Implement. Auto: zap, `sgdisk -n1:0:+1G -t1:ef00 -n2:0:0 -t2:8300`, `partprobe`. Dual: `sgdisk -nN:0:+1G -tN:ef00 -nM:0:0 -tM:8300` with N = max existing Num + 1, M = N + 1. btrfs root: create `@ @home @cache @log`, mount with `compress=zstd,noatime`, `@cache`→`/mnt/var/cache`, `@log`→`/mnt/var/log`. ESP → `/mnt/boot`. Manual: mkfs per FS for `Format` parts, `mkswap`/`swapon` for swap, mount `/` first then others by path depth.
- [ ] Step 3: `go test ./internal/plan` → PASS. Commit `plan: particionado y montaje`.

### Task 4: plan — system install

**Files:**
- Create: `internal/plan/system.go`, `internal/plan/system_test.go`

**Interfaces:**
- Consumes: Task 3 types.
- Produces: `func Packages(c config.Config) (repo []string, aur []string)`; `const FolioURL`; `Build` appends: pacstrap, fstab, base config, users, bootloader, extras, windows entry, cleanup.

- [ ] Step 1: Test `TestBuildHappyPath` (auto, limine, hyprland, kernel linux-cachyos, extras kitty+firefox, CraftApps true): `Packages` repo contains `linux-cachyos`, `linux-cachyos-headers`, `limine`, `hyprland`, `xdg-desktop-portal-hyprland`, `waybar`, `fuzzel`, `mako`, `kitty`, `firefox`; aur contains `wordcraft`; full plan text contains `pacstrap -K /mnt`, `genfstab -U /mnt`, `useradd -m -G wheel`, `/etc/greetd/config.toml`, `paru -S --needed --noconfirm`. `TestWindowsEntry` (dual, demo, limine) → plan text contains `bootmgfw.efi`.
- [ ] Step 2: Implement with these mappings:
  - Keymap ids → vconsole: `latam→la-latin1`, `es→es`, `us-intl→us-acentos`, `us→us`.
  - WM session cmd: hyprland `Hyprland`, niri `niri-session`, mangowc `mango`, sway `sway`; portals: hyprland `xdg-desktop-portal-hyprland`, niri `xdg-desktop-portal-gnome`, sway/mangowc `xdg-desktop-portal-wlr`. `mangowc` goes to the AUR list.
  - GPU: auto → package `chwd` + chroot `chwd -a`; nvidia `nvidia-open-dkms nvidia-utils`; amd-intel `mesa vulkan-radeon vulkan-intel`; vm `mesa`.
  - Extras ids → packages: `bluez→bluez bluez-utils` (+ enable `bluetooth`), `obs→obs-studio`, `folio` handled by FolioURL, others same name.
  - Bootloader: limine (copy `/usr/share/limine/BOOTX64.EFI` to `/boot/EFI/limine/`, `efibootmgr --create`, write `/boot/limine.conf`); systemd-boot (`bootctl install`, loader + entry files); grub (`grub-install --target=x86_64-efi --efi-directory=/boot --bootloader-id=CachyOS`, `GRUB_DISABLE_OS_PROBER=false` when Windows, `grub-mkconfig`); refind (`refind-install`). Root kernel cmdline uses `root=UUID=$(blkid -s UUID -o value ROOTDEV) rw` (+ `rootflags=subvol=@` for btrfs auto/dual).
  - Windows entry (any mode): for each non-formatted Windows ESP, limine `protocol: efi` with `path: guid(PARTUUID):/EFI/Microsoft/Boot/bootmgfw.efi`; grub via os-prober; refind automatic; systemd-boot none.
  - AUR: write `/etc/sudoers.d/99-os-installer` (`USER ALL=(ALL) NOPASSWD: ALL`), run `arch-chroot -u USER /mnt paru -S --needed --noconfirm …`, then remove the file.
- [ ] Step 3: `go test ./internal/plan` → PASS. Commit `plan: instalación del sistema`.

### Task 5: runner

**Files:**
- Create: `internal/runner/runner.go`, `internal/runner/runner_test.go`

**Interfaces:**
- Consumes: `plan.Step`, `plan.Action`
- Produces: `type Event struct{ Step, Total int; Title, Line string; Done bool; Err error }`; `func Run(ctx context.Context, steps []plan.Step, dryRun bool, log io.Writer, events chan<- Event) error` (closes nothing; sends one `Done` event at the end).

- [ ] Step 1: Test `TestRunDryRun`: two steps, dry-run → log contains each `Action.String()` prefixed `$ `, no file written. `TestRunReal`: `Shell: "echo hola"` and a `WriteFile` into `t.TempDir()` → file exists, log contains `hola`.
- [ ] Step 2: Implement: Argv via `exec.CommandContext`, Shell via `bash -c`, Stdin piped, stdout+stderr to log and as `Event.Line`; WriteFile with `os.MkdirAll` + write/append; stop at first error.
- [ ] Step 3: `go test ./internal/runner` → PASS. Commit `runner: ejecución y modo de prueba`.

### Task 6: UI — frame and simple screens

**Files:**
- Create: `internal/ui/styles.go`, `internal/ui/model.go`, `internal/ui/screens.go`, `internal/ui/data.go`, `internal/ui/model_test.go`

**Interfaces:**
- Consumes: `config.Config`, `sysinfo.Info`
- Produces: `func New(sys sysinfo.Info, opts Options) Model` with `type Options struct{ DryRun bool; LogPath string }`; `Model` implements `tea.Model`; `func (m Model) Config() config.Config`; step ids in order `welcome lang keymap tz disk boot kernel gpu wm user pkgs confirm install`.

- [ ] Step 1: Test `TestWalkHappyPath`: `New(sysinfo.Demo(), Options{DryRun:true})`, send `enter` through welcome…wm, type user `juan` + passwords on the user screen, `enter` through pkgs → model is on `confirm` and `m.Config().Validate()==nil`.
- [ ] Step 2: Implement the frame (title bar, header badge `◆ os-installer`, sidebar with ✓/›/·, bordered panel, footer with `bubbles/progress` gradient accent→violet and key help) and screens: welcome (ASCII logo from the mockup + checks), single-choice lists with `/` filter on timezone, user form (`textinput`, password echo `•`), packages (base line incl. paru, Craft Apps row, 2-column checklist), all data copied from the mockup.
- [ ] Step 3: `go test ./internal/ui` → PASS. Commit `ui: marco y pantallas simples`.

### Task 7: UI — disk screen

**Files:**
- Create: `internal/ui/disk.go`; Modify: `internal/ui/model.go`, `internal/ui/model_test.go`

- [ ] Step 1: Extend `TestWalkHappyPath` variant `TestWalkDual`: on disk screen press `tab` to switch to "Junto a Windows", continue → `Config().Mode==ModeDual`, `Disk=="/dev/nvme0n1"`.
- [ ] Step 2: Implement modes (tab cycles Automático / Junto a Windows / Manual), auto disk list + FS selector (←/→), dual view (Windows partitions + free space; blocks if <20 GB), manual table (↑↓ row, `f` format, `m` mount, `x` toggle format, `n` new partition, `d` delete; Windows rows tagged and not deletable), live validation lines like the mockup.
- [ ] Step 3: `go test ./internal/ui` → PASS. Commit `ui: pantalla de disco`.

### Task 8: UI — confirm, install and main

**Files:**
- Create: `internal/ui/install.go`, `cmd/os-installer/main.go`

- [ ] Step 1: Confirm screen (summary rows + red warning text per mode); `enter` on confirm builds `plan.Build` and starts `runner.Run` in a goroutine; install screen shows progress (Step/Total), last 8 log lines with ✓/spinner/·, and on finish "Reiniciar" hint; on error shows failed step + log path.
- [ ] Step 2: `main.go`: flags `--dry-run`, `--demo`, `--log`; not dry-run → require `os.Geteuid()==0` and `/sys/firmware/efi`, else print Spanish error and exit 1; `tea.NewProgram(m, tea.WithAltScreen())`.
- [ ] Step 3: `go build ./... && go vet ./... && go test ./...` → PASS; `go run ./cmd/os-installer --demo` starts (manual check). Commit `ui: confirmación, instalación y main`.

### Task 9: Distribution

**Files:**
- Create: `install.sh`, `.github/workflows/release.yml`, `README.md`

- [ ] Step 1: `install.sh`: `set -euo pipefail`; arch `x86_64→amd64`; download `https://github.com/craozy/os-installer/releases/latest/download/os-installer-linux-amd64` to a temp file, `chmod +x`, `exec "$bin" "$@" </dev/tty`.
- [ ] Step 2: `release.yml`: on tags `v*`: test, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/os-installer-linux-amd64 ./cmd/os-installer`, upload with `softprops/action-gh-release@v2`.
- [ ] Step 3: README in Spanish: what it is, the one-liner, `--dry-run` / `--demo`, how to build, how to cut a release (`git tag v0.1.0 && git push --tags`), warnings (backup, BitLocker, Fast Startup).
- [ ] Step 4: `bash -n install.sh` → no output. Commit `distribución: one-liner, release y README`.
