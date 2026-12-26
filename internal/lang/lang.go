// Package lang traduce los textos del instalador. Los textos se escriben en
// español en el código (son la "llave") y english tiene su versión en inglés.
// Un texto sin traducción se muestra tal cual, en español.
package lang

import (
	"fmt"
	"strings"
)

// Lang es el idioma de la interfaz.
type Lang string

const (
	ES Lang = "es"
	EN Lang = "en"
)

// Of interpreta un idioma ("en", "en_US.UTF-8", "es"…). Lo que no sea inglés,
// y el valor vacío, es español: así los textos del código se usan tal cual.
func Of(s string) Lang {
	if strings.HasPrefix(strings.ToLower(s), "en") {
		return EN
	}
	return ES
}

// T traduce un texto.
func (l Lang) T(s string) string {
	if l == EN {
		if t, ok := english[s]; ok {
			return t
		}
	}
	return s
}

// F traduce un formato (como fmt.Sprintf) y lo completa con args.
func (l Lang) F(format string, args ...any) string {
	return fmt.Sprintf(l.T(format), args...)
}

// Known dice si un texto tiene traducción al inglés.
func Known(s string) bool {
	_, ok := english[s]
	return ok
}
