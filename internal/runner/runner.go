// Package runner ejecuta (o simula) los pasos del plan y avisa el progreso.
package runner

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/craozy/os-installer/internal/plan"
)

// Event cuenta qué está pasando. Step va de 1 a Total.
type Event struct {
	Step, Total int
	Title, Line string
	Done        bool
	Err         error
	Warnings    []string // pasos opcionales que fallaron (solo en el evento final)
}

// Run ejecuta los pasos en orden y se detiene en el primer error.
// Con dryRun solo escribe los comandos en el log. Si events no es nil,
// manda eventos y uno final con Done=true.
func Run(ctx context.Context, steps []plan.Step, dryRun bool, log io.Writer, events chan<- Event) error {
	send := func(e Event) {
		if events != nil {
			events <- e
		}
	}
	total := len(steps)
	var warnings []string
	for i, st := range steps {
		fmt.Fprintf(log, "\n== [%d/%d] %s\n", i+1, total, st.Title)
		send(Event{Step: i + 1, Total: total, Title: st.Title})
		for _, a := range st.Actions {
			line := a.String()
			fmt.Fprintln(log, "$ "+line)
			send(Event{Step: i + 1, Total: total, Title: st.Title, Line: "$ " + line})
			if dryRun {
				continue
			}
			if err := runAction(ctx, a, log, func(l string) {
				send(Event{Step: i + 1, Total: total, Title: st.Title, Line: l})
			}); err != nil {
				if a.Optional {
					w := "no se pudo: " + line
					warnings = append(warnings, w)
					fmt.Fprintln(log, "AVISO: "+w+": "+err.Error())
					send(Event{Step: i + 1, Total: total, Title: st.Title, Line: "! " + w})
					continue
				}
				err = fmt.Errorf("%s: %s: %w", st.Title, line, err)
				fmt.Fprintln(log, "ERROR: "+err.Error())
				send(Event{Step: i + 1, Total: total, Title: st.Title, Done: true, Err: err})
				return err
			}
		}
	}
	send(Event{Step: total, Total: total, Done: true, Warnings: warnings})
	return nil
}

func runAction(ctx context.Context, a plan.Action, log io.Writer, onLine func(string)) error {
	if a.WriteFile != "" {
		if err := os.MkdirAll(filepath.Dir(a.WriteFile), 0o755); err != nil {
			return err
		}
		flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		if a.Append {
			flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		}
		perm := os.FileMode(0o644)
		if strings.Contains(a.WriteFile, "/sudoers.d/") {
			perm = 0o440
		}
		f, err := os.OpenFile(a.WriteFile, flags, perm)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.WriteString(a.Content)
		return err
	}

	var cmd *exec.Cmd
	if a.Shell != "" {
		cmd = exec.CommandContext(ctx, "bash", "-c", a.Shell)
	} else {
		cmd = exec.CommandContext(ctx, a.Argv[0], a.Argv[1:]...)
	}
	if a.Stdin != "" {
		cmd.Stdin = strings.NewReader(a.Stdin)
	}
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			fmt.Fprintln(log, sc.Text())
			onLine(sc.Text())
		}
		io.Copy(io.Discard, pr)
	}()
	err := cmd.Run()
	pw.Close()
	wg.Wait()
	return err
}
