package site

import (
	"html/template"
	"strings"
	"unicode"
)

// fonctions : petites aides utilisables dans les templates, par exemple {{slug .Nom}}.
var fonctions = template.FuncMap{
	"slug":      slug,
	"initiales": initiales,
}

// slug transforme "R&B" en "r-b" ou "Rap US" en "rap-us" (pour les classes CSS).
func slug(s string) string {
	var b strings.Builder
	tiret := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			tiret = false
		} else if !tiret && b.Len() > 0 {
			b.WriteByte('-')
			tiret = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// initiales : "Daft Punk" donne "DP", "PNL" reste "PNL" (3 lettres au plus).
func initiales(nom string) string {
	mots := strings.Fields(nom)
	if len(mots) == 1 {
		r := []rune(mots[0])
		return strings.ToUpper(string(r[:min(3, len(r))]))
	}
	var b strings.Builder
	for _, m := range mots[:min(2, len(mots))] {
		b.WriteRune(unicode.ToUpper([]rune(m)[0]))
	}
	return b.String()
}
