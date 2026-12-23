// Package ui tiene las pantallas del instalador, hechas con Bubble Tea.
// La UI solo llena un config.Config; instalar lo hacen plan y runner.
package ui

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/plan"
	"github.com/craozy/os-installer/internal/runner"
	"github.com/craozy/os-installer/internal/sysinfo"
)

// Options son las opciones de arranque.
type Options struct {
	DryRun  bool
	LogPath string
	Version string
	Log     io.Writer // si es nil se abre LogPath
}

// choice es una lista de una sola opción, con filtro opcional.
type choice struct {
	items     []item
	sel       int // índice elegido (en items)
	filter    string
	filtering bool
}

func (c *choice) visible() []int {
	var idx []int
	f := strings.ToLower(c.filter)
	for i, it := range c.items {
		if f == "" || strings.Contains(strings.ToLower(it.Label), f) {
			idx = append(idx, i)
		}
	}
	return idx
}

func (c *choice) move(d int) {
	vis := c.visible()
	if len(vis) == 0 {
		return
	}
	pos := 0
	for i, v := range vis {
		if v == c.sel {
			pos = i
		}
	}
	pos = (pos + d + len(vis)) % len(vis)
	c.sel = vis[pos]
}

func (c *choice) value() string { return c.items[c.sel].Value }

// Model es el estado de todo el instalador.
type Model struct {
	sys  sysinfo.Info
	opts Options

	step          stepID
	width, height int
	msg           string // aviso de la pantalla actual

	lists map[stepID]*choice

	// disco
	mode      config.DiskMode
	autoDisk  int // índice en sys.Disks
	dualDisk  int // índice en sys.Disks
	fs        choice
	manual    []config.Partition
	manualCur int
	sizeEdit  bool
	sizePart  int
	sizeInput textinput.Model

	// usuario
	inputs   []textinput.Model
	focus    int // 0..len(inputs) (el último es la casilla de root)
	sameRoot bool

	// paquetes
	pkgs   []pkgItem
	pkgCur int // posición en pkgOrder()

	// instalación
	bar      progress.Model
	spin     spinner.Model
	events   chan runner.Event
	curStep  int
	total    int
	curTitle string
	lines    []string
	done     bool
	err      error
	warnings []string
}

// New arma el modelo con los valores por defecto del diseño.
func New(sys sysinfo.Info, opts Options) Model {
	if opts.LogPath == "" {
		opts.LogPath = "/tmp/os-installer.log"
	}
	m := Model{
		sys: sys, opts: opts, width: 110, height: 34,
		lists: map[stepID]*choice{
			sLang:   {items: langItems},
			sKeymap: {items: keymapItems},
			sTZ:     {items: tzItems},
			sBoot:   {items: bootItems},
			sKernel: {items: kernelItems},
			sGPU:    {items: gpuItems},
			sWM:     {items: wmItems},
			sShell:  {items: shellItems},
		},
		fs:       choice{items: fsItems},
		sameRoot: true,
		pkgs:     append([]pkgItem(nil), pkgDefaults...),
		bar:      progress.New(progress.WithGradient(string(cAccent), string(cViolet)), progress.WithoutPercentage()),
		spin:     spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(sAccent)),
	}
	// Disco sugerido: el primero sin Windows; si todos tienen, el primero.
	for i, d := range sys.Disks {
		if !d.HasWindows {
			m.autoDisk = i
			break
		}
	}
	for i, d := range sys.Disks {
		if d.HasWindows {
			m.dualDisk = i
			break
		}
	}
	m.manual = initialManual(sys)
	m.sizeInput = textinput.New()
	m.sizeInput.Prompt, m.sizeInput.Placeholder, m.sizeInput.Width, m.sizeInput.CharLimit = "", "resto", 5, 5

	fields := []struct {
		ph, val string
		pass    bool
	}{
		{"cachy-pc", "cachy-pc", false},
		{"Tu nombre", "", false},
		{"ej: juan", "", false},
		{"••••••••", "", true},
		{"••••••••", "", true},
	}
	for _, f := range fields {
		ti := textinput.New()
		ti.Placeholder = f.ph
		ti.SetValue(f.val)
		ti.Prompt = ""
		ti.Width = 32
		ti.PlaceholderStyle = sDim
		ti.TextStyle = sBright
		if f.pass {
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
		}
		m.inputs = append(m.inputs, ti)
	}
	m.inputs[0].Focus()
	return m
}

// Init arranca el spinner.
func (m Model) Init() tea.Cmd { return m.spin.Tick }

// Config arma el pedido a partir de lo elegido en pantalla.
func (m Model) Config() config.Config {
	c := config.Config{
		Locale:           m.lists[sLang].value(),
		Keymap:           m.lists[sKeymap].value(),
		Timezone:         m.lists[sTZ].value(),
		Mode:             m.mode,
		RootFS:           m.fs.value(),
		Bootloader:       m.lists[sBoot].value(),
		Kernel:           m.lists[sKernel].value(),
		GPU:              m.lists[sGPU].value(),
		WM:               m.lists[sWM].value(),
		DesktopShell:     m.shellValue(),
		Hostname:         strings.TrimSpace(m.inputs[0].Value()),
		FullName:         strings.TrimSpace(m.inputs[1].Value()),
		User:             strings.TrimSpace(m.inputs[2].Value()),
		Password:         m.inputs[3].Value(),
		SameRootPassword: m.sameRoot,
		CraftApps:        m.craftOn(),
	}
	switch m.mode {
	case config.ModeAuto:
		if len(m.sys.Disks) > 0 {
			c.Disk = m.sys.Disks[m.autoDisk].Path
		}
	case config.ModeDual:
		if len(m.sys.Disks) > 0 {
			c.Disk = m.sys.Disks[m.dualDisk].Path
		}
	case config.ModeManual:
		c.Parts = append([]config.Partition(nil), m.manual...)
	}
	for _, p := range m.pkgs {
		if p.ID == engramID && !m.anyAgent() {
			continue // sin agentes, Engram no tiene a quién darle memoria
		}
		if p.On && p.ID != craftID {
			c.Packages = append(c.Packages, p.ID)
		}
	}
	return c
}

// Update recibe teclas y eventos.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case eventMsg:
		return m.onEvent(runner.Event(msg))
	case tea.KeyMsg:
		return m.onKey(msg)
	}
	return m, nil
}

func (m Model) onKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if key == "ctrl+c" {
		if m.step == sInstall && !m.done && !m.opts.DryRun {
			m.msg = "La instalación está en curso: esperá a que termine."
			return m, nil
		}
		return m, tea.Quit
	}
	if m.step == sInstall {
		if m.done && (key == "q" || key == "enter") {
			return m, tea.Quit
		}
		return m, nil
	}

	if m.step == sDisk && m.sizeEdit {
		return m.sizeKey(k)
	}

	// El filtro de zona horaria se come las teclas mientras está activo.
	if l := m.lists[m.step]; l != nil && l.filtering {
		switch key {
		case "enter", "esc":
			l.filtering = false
		case "backspace":
			if len(l.filter) > 0 {
				l.filter = l.filter[:len(l.filter)-1]
			}
		default:
			if k.Type == tea.KeyRunes {
				l.filter += string(k.Runes)
			}
		}
		if vis := l.visible(); len(vis) > 0 && !contains(vis, l.sel) {
			l.sel = vis[0]
		}
		return m, nil
	}

	if m.step == sUser {
		return m.userKey(k)
	}

	switch key {
	case "esc":
		return m.back(), nil
	case "enter":
		return m.next()
	}

	switch m.step {
	case sDisk:
		return m.diskKey(key), nil
	case sPkgs:
		return m.pkgKey(key), nil
	}
	if l := m.lists[m.step]; l != nil {
		switch key {
		case "up", "k", "down", "j":
			d := 1
			if key == "up" || key == "k" {
				d = -1
			}
			l.move(d)
			// En Shell se saltean las que no andan con el entorno elegido.
			for i := 0; m.step == sShell && !m.shellOK(l.sel) && i < len(l.items); i++ {
				l.move(d)
			}
		case "/":
			if m.step == sTZ {
				l.filtering, l.filter = true, ""
			}
		}
	}
	return m, nil
}

// shellOK dice si la shell de la opción i anda con el entorno elegido.
func (m Model) shellOK(i int) bool {
	id := m.lists[sShell].items[i].Value
	if id == "none" {
		return true
	}
	sh, ok := plan.FindShell(id)
	return ok && sh.Supports(m.lists[sWM].value())
}

// shellValue es la shell elegida; si no anda con el entorno (porque se cambió
// de entorno después), vuelve a "none".
func (m Model) shellValue() string {
	l := m.lists[sShell]
	if !m.shellOK(l.sel) {
		return "none"
	}
	return l.value()
}

func contains(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (m Model) back() Model {
	if m.step > sWelcome {
		m.step--
		m.msg = ""
	}
	return m
}

// next valida la pantalla actual y avanza.
func (m Model) next() (tea.Model, tea.Cmd) {
	m.msg = ""
	switch m.step {
	case sDisk:
		if err := m.diskError(); err != "" {
			m.msg = err
			return m, nil
		}
	case sUser:
		if err := m.userError(); err != "" {
			m.msg = err
			return m, nil
		}
	case sConfirm:
		if err := m.Config().Validate(); err != nil {
			m.msg = err.Error()
			return m, nil
		}
		return m.startInstall()
	}
	if m.step < sConfirm {
		m.step++
	}
	return m, nil
}

func (m Model) userKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	last := len(m.inputs) // índice de la casilla de root
	switch key {
	case "esc":
		return m.back(), nil
	case "tab", "down":
		m.setFocus((m.focus + 1) % (last + 1))
		return m, nil
	case "shift+tab", "up":
		m.setFocus((m.focus + last) % (last + 1))
		return m, nil
	case "enter":
		if m.userError() == "" {
			return m.next()
		}
		m.setFocus((m.focus + 1) % (last + 1))
		return m, nil
	case " ":
		if m.focus == last {
			m.sameRoot = !m.sameRoot
			return m, nil
		}
	}
	if m.focus < last {
		var cmd tea.Cmd
		m.inputs[m.focus], cmd = m.inputs[m.focus].Update(k)
		return m, cmd
	}
	return m, nil
}

func (m *Model) setFocus(i int) {
	m.focus = i
	for j := range m.inputs {
		if j == i {
			m.inputs[j].Focus()
		} else {
			m.inputs[j].Blur()
		}
	}
}

func (m Model) userError() string {
	c := m.Config()
	switch {
	case c.Hostname == "":
		return "Falta el nombre del equipo."
	case c.User == "":
		return "Falta el usuario."
	case !isValidUser(c.User):
		return "El usuario va en minúsculas, sin espacios ni tildes."
	case c.Password == "":
		return "Falta la contraseña."
	case c.Password != m.inputs[4].Value():
		return "Las contraseñas no coinciden."
	}
	return ""
}

func isValidUser(u string) bool {
	return config.Config{Hostname: "x", User: u, Password: "x", Disk: "x"}.Validate() == nil
}

// anyAgent dice si hay algún agente de IA marcado.
func (m Model) anyAgent() bool {
	for _, p := range m.pkgs {
		for _, a := range aiAgents {
			if p.ID == a && p.On {
				return true
			}
		}
	}
	return false
}

func (m Model) craftOn() bool {
	for _, p := range m.pkgs {
		if p.ID == craftID {
			return p.On
		}
	}
	return false
}

// pkgLayout devuelve, por columna, los índices de m.pkgs en el orden en que se ven.
func (m Model) pkgLayout() [][]int {
	cols := make([][]int, len(pkgColumns))
	for c, cats := range pkgColumns {
		for _, cat := range cats {
			for i, p := range m.pkgs {
				if p.Cat == cat {
					cols[c] = append(cols[c], i)
				}
			}
		}
	}
	return cols
}

// pkgOrder es la lista plana: columna 1 de arriba abajo, después la 2 y la 3.
func (m Model) pkgOrder() []int {
	var order []int
	for _, col := range m.pkgLayout() {
		order = append(order, col...)
	}
	return order
}

func (m Model) pkgKey(key string) Model {
	order := m.pkgOrder()
	n := len(order)
	if n == 0 {
		return m
	}
	// Columna y fila de la posición actual, para moverse de costado.
	cols := m.pkgLayout()
	col, row, start := 0, 0, 0
	for c, items := range cols {
		if m.pkgCur < start+len(items) {
			col, row = c, m.pkgCur-start
			break
		}
		start += len(items)
	}
	jump := func(to int) {
		if to < 0 || to >= len(cols) || len(cols[to]) == 0 {
			return
		}
		s := 0
		for c := 0; c < to; c++ {
			s += len(cols[c])
		}
		m.pkgCur = s + min(row, len(cols[to])-1)
	}
	switch key {
	case "up", "k":
		m.pkgCur = (m.pkgCur + n - 1) % n
	case "down", "j":
		m.pkgCur = (m.pkgCur + 1) % n
	case "left", "h":
		jump(col - 1)
	case "right", "l":
		jump(col + 1)
	case " ", "x":
		m.pkgs = append([]pkgItem(nil), m.pkgs...)
		i := order[m.pkgCur]
		if m.pkgs[i].ID == engramID && !m.pkgs[i].On && !m.anyAgent() {
			m.msg = "Engram necesita al menos un agente de IA: marcá Claude Code, OpenCode o Codex."
			return m
		}
		m.msg = ""
		m.pkgs[i].On = !m.pkgs[i].On
	}
	return m
}

// View dibuja la pantalla completa.
func (m Model) View() string {
	w := max(m.width, 80)
	h := max(m.height, 24)

	header := lipgloss.JoinHorizontal(lipgloss.Center,
		sBadge.Render("◆ os-installer"), " ", sDim.Render("instalador mínimo de CachyOS"))
	right := sDim.Render(fmt.Sprintf("paso %s de %d · %s",
		sBright.Render(fmt.Sprint(int(m.step)+1)), int(numSteps), m.version()))
	gap := w - lipgloss.Width(header) - lipgloss.Width(right)
	header += strings.Repeat(" ", max(gap, 1)) + right

	bodyH := h - 5
	side := m.sidebar(bodyH)
	panelW := w - lipgloss.Width(side) - 1
	panel := sPanel.Width(panelW - 2).Height(bodyH - 2).MaxHeight(bodyH).Render(m.panel(panelW - 6))
	body := lipgloss.JoinHorizontal(lipgloss.Top, side, " ", panel)

	return lipgloss.JoinVertical(lipgloss.Left, header, body, m.footer(w))
}

func (m Model) version() string {
	if m.opts.Version == "" {
		return "dev"
	}
	return m.opts.Version
}

func (m Model) sidebar(h int) string {
	var b strings.Builder
	b.WriteString(sDim.Render("PASOS") + "\n")
	for i := stepID(0); i < numSteps; i++ {
		num := fmt.Sprintf("%02d", int(i)+1)
		label := steps[i].Label
		switch {
		case i < m.step:
			b.WriteString(sOK.Render("✓") + " " + sDim.Render(num) + " " + sText.Render(label))
		case i == m.step:
			b.WriteString(sSel.Render(sAccent.Render("›") + " " + sDim.Render(num) + " " + sBright.Render(fmt.Sprintf("%-20s", label))))
		default:
			b.WriteString(sDim.Render("· " + num + " " + label))
		}
		b.WriteString("\n")
	}
	return sSidebar.Width(26).Height(h - 2).Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) footer(w int) string {
	pct := float64(m.step) / float64(numSteps-1)
	if m.step == sInstall && m.total > 0 {
		pct = 1
	}
	m.bar.Width = 30
	left := m.bar.ViewAs(pct) + " " + sDim.Render(fmt.Sprintf("%3.0f%%", pct*100))
	back := sDim.Render("esc") + " Atrás"
	nextLabel := "Siguiente"
	switch m.step {
	case sConfirm:
		nextLabel = "Instalar"
	case sInstall:
		nextLabel = "Salir (q)"
		back = ""
	}
	right := back + "   " + sBadge.Render("enter "+nextLabel)
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	line := left + strings.Repeat(" ", max(gap, 1)) + right
	help := sDim.Render("↑/↓ mover · espacio marcar · enter siguiente · esc atrás · / filtrar · ctrl+c salir")
	return line + "\n" + help
}
