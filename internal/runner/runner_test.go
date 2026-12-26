package runner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craozy/os-installer/internal/lang"
	"github.com/craozy/os-installer/internal/plan"
)

func TestRunDryRun(t *testing.T) {
	file := filepath.Join(t.TempDir(), "no-existe.txt")
	steps := []plan.Step{
		{Title: "Uno", Actions: []plan.Action{{Argv: []string{"echo", "hola"}}}},
		{Title: "Dos", Actions: []plan.Action{{WriteFile: file, Content: "x"}}},
	}
	var log bytes.Buffer
	if err := Run(context.Background(), steps, true, &log, nil, lang.ES); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "$ echo hola") || !strings.Contains(log.String(), "$ escribir "+file) ||
		!strings.Contains(log.String(), "== Tiempos") || !strings.Contains(log.String(), "total") {
		t.Errorf("log inesperado:\n%s", log.String())
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("en modo prueba no se debería escribir nada")
	}
}

func TestRunReal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "archivo.txt")
	steps := []plan.Step{{Title: "Real", Actions: []plan.Action{
		{Shell: "echo hola"},
		{WriteFile: file, Content: "contenido\n"},
	}}}
	var log bytes.Buffer
	events := make(chan Event, 10)
	if err := Run(context.Background(), steps, false, &log, events, lang.ES); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "hola") {
		t.Errorf("falta la salida del comando en el log:\n%s", log.String())
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "contenido\n" {
		t.Errorf("archivo mal escrito: %q %v", b, err)
	}
	close(events)
	var last Event
	for e := range events {
		last = e
	}
	if !last.Done || last.Err != nil {
		t.Errorf("el último evento debería ser Done sin error: %+v", last)
	}
}

func TestRunOptionalFailureContinues(t *testing.T) {
	file := filepath.Join(t.TempDir(), "despues.txt")
	steps := []plan.Step{{Title: "Extras", Actions: []plan.Action{
		{Shell: "exit 1", Optional: true},
		{WriteFile: file, Content: "ok"},
	}}}
	var log bytes.Buffer
	events := make(chan Event, 10)
	if err := Run(context.Background(), steps, false, &log, events, lang.ES); err != nil {
		t.Fatalf("un paso opcional no debería frenar la instalación: %v", err)
	}
	close(events)
	var last Event
	for e := range events {
		last = e
	}
	if len(last.Warnings) != 1 {
		t.Errorf("esperaba 1 aviso, hay %v", last.Warnings)
	}
	if _, err := os.Stat(file); err != nil {
		t.Error("después del paso opcional fallido se tiene que seguir instalando")
	}
}
