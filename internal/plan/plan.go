// Package plan convierte el pedido (config.Config) en una lista ordenada de
// pasos con sus comandos. No ejecuta nada: eso lo hace el paquete runner.
package plan

import (
	"strings"

	"github.com/craozy/os-installer/internal/config"
	"github.com/craozy/os-installer/internal/lang"
	"github.com/craozy/os-installer/internal/sysinfo"
)

// Target es donde se monta el sistema nuevo.
const Target = "/mnt"

// Action es una sola cosa para hacer. Se usa exactamente uno de:
// Argv (un comando), Shell (un comando de bash) o WriteFile (escribir un archivo).
type Action struct {
	Argv      []string
	Shell     string
	Stdin     string // se pasa al comando; no se muestra en el log (contraseñas)
	Optional  bool   // si falla, se avisa y la instalación sigue (paquetes extra)
	WriteFile string
	Content   string
	Append    bool
}

// String muestra la acción como una línea de terminal, en español.
func (a Action) String() string { return a.Text(lang.ES) }

// Text muestra la acción como una línea de terminal, para el log y --dry-run.
func (a Action) Text(l lang.Lang) string {
	var s string
	switch {
	case a.WriteFile != "" && a.Append:
		s = l.T("agregar a ") + a.WriteFile
	case a.WriteFile != "":
		s = l.T("escribir ") + a.WriteFile
	case a.Shell != "":
		s = a.Shell
	default:
		parts := make([]string, len(a.Argv))
		for i, p := range a.Argv {
			if p == "" || strings.ContainsAny(p, " '\"\\$") {
				p = "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
			}
			parts[i] = p
		}
		s = strings.Join(parts, " ")
	}
	if a.Stdin != "" {
		s += l.T(" <<< (oculto)")
	}
	return s
}

// Step es un paso con título, como "Formateando particiones".
type Step struct {
	Title   string
	Actions []Action
}

func run(argv ...string) Action { return Action{Argv: argv} }
func sh(cmd string) Action      { return Action{Shell: cmd} }
func chroot(argv ...string) Action {
	return Action{Argv: append([]string{"arch-chroot", Target}, argv...)}
}

// write escribe un archivo dentro del sistema nuevo (path relativo a /).
func write(path, content string) Action {
	return Action{WriteFile: Target + path, Content: content}
}

// Text junta todas las acciones en un solo texto (útil para tests y resúmenes).
func Text(steps []Step) string {
	var b strings.Builder
	for _, st := range steps {
		b.WriteString("# " + st.Title + "\n")
		for _, a := range st.Actions {
			b.WriteString(a.String() + "\n")
			if a.WriteFile != "" {
				b.WriteString(a.Content + "\n")
			}
		}
	}
	return b.String()
}

// Build arma el plan completo de la instalación.
func Build(c config.Config, sys sysinfo.Info) []Step {
	d := diskSteps(c, sys)
	steps := append([]Step{releaseStep(touchedDisks(c), lang.Of(c.Lang))}, d.Steps...)
	steps = append(steps, systemSteps(c, sys, d)...)
	return steps
}
