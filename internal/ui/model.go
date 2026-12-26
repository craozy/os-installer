// Package ui tiene las pantallas del instalador, hechas con Bubble Tea.
// La UI solo llena un config.Config; instalar lo hacen plan y runner.
package ui

import (
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/lang"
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
	Lang    string    // idioma de la interfaz: "en" (por defecto) o "es"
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

// Valores que vienen marcados de entrada. La zona horaria queda en la primera
// de la lista (Buenos Aires).
const (
	defaultLocale   = "en_US.UTF-8"
	defaultKeymap   = "us"
	defaultHostname = "arch"
)

// preselect arma una lista con la opción value ya elegida (o la primera si no está).
func preselect(items []item, value string) *choice {
	c := &choice{items: items}
	for i, it := range items {
		if it.Value == value {
			c.sel = i
		}
	}
	return c
}

// Model es el estado de todo el instalador.
type Model struct {
	sys  sysinfo.Info
	opts Options
	lang lang.Lang // idioma de la interfaz; se cambia en la Bienvenida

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
	focus    int // posición en userFields; len(userFields) es la casilla de root
	sameRoot bool

	// paquetes
	pkgs   []pkgItem
	pkgCur int // posición en pkgOrder()

	// instalación
	spin     spinner.Model
	events   chan runner.Event
	curStep  int
	total    int
	curTitle string
	titles   []string // títulos de todos los pasos del plan
	started  time.Time
	elapsed  time.Duration // lo que tardó, cuando termina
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
			sLang:   preselect(langItems, defaultLocale),
			sKeymap: preselect(keymapItems, defaultKeymap),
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
	m.sizeInput.Prompt, m.sizeInput.Width, m.sizeInput.CharLimit = "", 5, 5

	fields := []struct {
		ph, val string
		pass    bool
	}{
		{defaultHostname, defaultHostname, false},
		{"", "", false}, // los textos de ayuda los pone setLang
		{"", "", false},
		{"••••••••", "", true},
		{"••••••••", "", true},
	}
	for _, f := range fields {
		ti := textinput.New()
		ti.Placeholder = f.ph
		ti.SetValue(f.val)
		ti.Prompt = ""
		ti.Width = 30
		ti.PlaceholderStyle = sDim
		ti.TextStyle = sBright
		if f.pass {
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
		}
		m.inputs = append(m.inputs, ti)
	}
	m.inputs[userFields[0]].Focus()
	m.setLang(lang.EN)
	if opts.Lang != "" {
		m.setLang(lang.Of(opts.Lang))
	}
	return m
}

// setLang cambia el idioma de la interfaz y marca el idioma del sistema que le
// corresponde (el teclado no se toca: depende del teclado físico).
func (m *Model) setLang(l lang.Lang) {
	m.lang = l
	locale := defaultLocale
	if l == lang.ES {
		locale = "es_AR.UTF-8"
	}
	m.lists[sLang] = preselect(langItems, locale)
	m.sizeInput.Placeholder = m.T("resto")
	m.inputs[1].Placeholder = m.T("Tu nombre")
	m.inputs[2].Placeholder = m.T("ej: juan")
}

// T traduce un texto de la interfaz; F, un formato.
func (m Model) T(s string) string           { return m.lang.T(s) }
func (m Model) F(f string, a ...any) string { return m.lang.F(f, a...) }

// Init arranca el spinner.
func (m Model) Init() tea.Cmd { return m.spin.Tick }

// Config arma el pedido a partir de lo elegido en pantalla.
func (m Model) Config() config.Config {
	c := config.Config{
		Lang:             string(m.lang),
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
			m.msg = m.T("La instalación está en curso: esperá a que termine.")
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

	// En la Bienvenida, ←/→ (o tab) cambia el idioma del instalador.
	if m.step == sWelcome {
		switch key {
		case "left", "right", "h", "l", "tab", "shift+tab":
			if m.lang == lang.EN {
				m.setLang(lang.ES)
			} else {
				m.setLang(lang.EN)
			}
			return m, nil
		}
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
	if l := m.lists[m.step]; l != nil && m.step == sWM {
		switch key { // tarjetas de a dos por fila
		case "left", "h":
			l.move(-1)
		case "right", "l":
			l.move(1)
		case "up", "k":
			l.move(-2)
		case "down", "j":
			l.move(2)
		}
		return m, nil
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
	last := len(userFields) // posición de la casilla de root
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
		i := userFields[m.focus]
		var cmd tea.Cmd
		m.inputs[i], cmd = m.inputs[i].Update(k)
		return m, cmd
	}
	return m, nil
}

func (m *Model) setFocus(pos int) {
	m.focus = pos
	for j := range m.inputs {
		if pos < len(userFields) && j == userFields[pos] {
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
		return m.T("Falta el nombre del equipo.")
	case c.User == "":
		return m.T("Falta el usuario.")
	case !isValidUser(c.User):
		return m.T("El usuario va en minúsculas, sin espacios ni tildes.")
	case c.Password == "":
		return m.T("Falta la contraseña.")
	case c.Password != m.inputs[4].Value():
		return m.T("Las contraseñas no coinciden.")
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

// pkgRow es una fila de la pantalla de paquetes: dos categorías lado a lado.
type pkgRow struct {
	cats  [2]string
	items [2][]int // índices de m.pkgs
}

func (m Model) pkgRows() []pkgRow {
	var rows []pkgRow
	for c := 0; c < len(pkgCats); c += 2 {
		var r pkgRow
		for side := 0; side < 2 && c+side < len(pkgCats); side++ {
			r.cats[side] = pkgCats[c+side]
			for i, p := range m.pkgs {
				if p.Cat == pkgCats[c+side] {
					r.items[side] = append(r.items[side], i)
				}
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// pkgOrder es la lista plana en orden de lectura: fila por fila, primero la
// categoría de la izquierda y después la de la derecha.
func (m Model) pkgOrder() []int {
	var order []int
	for _, r := range m.pkgRows() {
		order = append(order, r.items[0]...)
		order = append(order, r.items[1]...)
	}
	return order
}

func (m Model) pkgKey(key string) Model {
	order := m.pkgOrder()
	n := len(order)
	if n == 0 {
		return m
	}
	rows := m.pkgRows()
	// Fila, lado y posición de la ficha actual, para subir y bajar.
	row, side, idx, pos := 0, 0, 0, 0
	for r, rw := range rows {
		for s := 0; s < 2; s++ {
			for k := range rw.items[s] {
				if pos == m.pkgCur {
					row, side, idx = r, s, k
				}
				pos++
			}
		}
	}
	posOf := func(r, s, k int) int {
		p := 0
		for i := 0; i < r; i++ {
			p += len(rows[i].items[0]) + len(rows[i].items[1])
		}
		if s == 1 {
			p += len(rows[r].items[0])
		}
		return p + k
	}
	vertical := func(d int) {
		for step := 1; step <= len(rows); step++ {
			r := ((row+d*step)%len(rows) + len(rows)) % len(rows)
			s := side
			if len(rows[r].items[s]) == 0 {
				s = 1 - s
			}
			if len(rows[r].items[s]) > 0 {
				m.pkgCur = posOf(r, s, min(idx, len(rows[r].items[s])-1))
				return
			}
		}
	}
	switch key {
	case "left", "h":
		m.pkgCur = (m.pkgCur + n - 1) % n
	case "right", "l":
		m.pkgCur = (m.pkgCur + 1) % n
	case "up", "k":
		vertical(-1)
	case "down", "j":
		vertical(1)
	case " ", "x":
		m.pkgs = append([]pkgItem(nil), m.pkgs...)
		i := order[m.pkgCur]
		if m.pkgs[i].ID == engramID && !m.pkgs[i].On && !m.anyAgent() {
			m.msg = m.T("Engram necesita al menos un agente de IA: marcá Claude Code, OpenCode o Codex.")
			return m
		}
		m.msg = ""
		m.pkgs[i].On = !m.pkgs[i].On
	}
	return m
}
