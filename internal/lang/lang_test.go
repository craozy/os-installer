package lang

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestAllTranslated recorre el código buscando textos que pasan por T("…") o
// F("…") y controla que todos tengan su versión en inglés.
func TestAllTranslated(t *testing.T) {
	call := regexp.MustCompile(`\.(?:T|F)\("((?:[^"\\]|\\.)*)"`)
	found := 0
	for _, dir := range []string{"../../internal", "../../cmd"} {
		filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, _ := os.ReadFile(path)
			for _, m := range call.FindAllStringSubmatch(string(src), -1) {
				s, err := strconv.Unquote(`"` + m[1] + `"`)
				if err != nil {
					t.Errorf("%s: no se pudo leer %q", path, m[1])
					continue
				}
				found++
				if !Known(s) {
					t.Errorf("%s: falta la traducción de %q", path, s)
				}
			}
			return nil
		})
	}
	if found < 100 {
		t.Fatalf("encontré solo %d textos: ¿cambió la forma de llamar a T?", found)
	}
}

// TestSameVerbs controla que cada traducción tenga los mismos %s y %d, en el
// mismo orden, que su texto en español.
func TestSameVerbs(t *testing.T) {
	verbs := regexp.MustCompile(`%[sdv]`)
	for es, en := range english {
		if a, b := verbs.FindAllString(es, -1), verbs.FindAllString(en, -1); strings.Join(a, "") != strings.Join(b, "") {
			t.Errorf("%q → %q: los %%s/%%d no coinciden", es, en)
		}
	}
}

func TestTranslate(t *testing.T) {
	if EN.T("Siguiente →") != "Next →" || ES.T("Siguiente →") != "Siguiente →" {
		t.Error("T no traduce")
	}
	if EN.F("paso %d de %d", 3, 14) != "step 3 of 14" {
		t.Errorf("F dio %q", EN.F("paso %d de %d", 3, 14))
	}
	if Of("") != ES || Of("en_US.UTF-8") != EN || Of("es") != ES {
		t.Error("Of interpreta mal el idioma")
	}
}
