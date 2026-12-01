package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var sinAcento = strings.NewReplacer("á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e", "í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o", "ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n", "ç", "c", "ﬁ", "fi", "ﬂ", "fl")

// Debe coincidir con VACIAS en web/buscar.js.
var vacias = map[string]bool{"al": true, "con": true, "de": true, "del": true, "el": true, "en": true,
	"es": true, "la": true, "las": true, "lo": true, "los": true, "por": true, "que": true,
	"se": true, "su": true, "un": true, "una": true, "para": true}

var reCorte = regexp.MustCompile(`(\p{L})[-\x{00AD}\x{2010}]\n(\p{Ll})`)

// plegar quita acentos y mayúsculas para que la búsqueda sea tolerante.
func plegar(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, strings.ToLower(s))
	return sinAcento.Replace(s)
}

func terminos(s string) []string {
	s = plegar(reCorte.ReplaceAllString(s, "$1$2"))
	partes := strings.FieldsFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	return slices.DeleteFunc(partes, func(p string) bool { return len(p) < 2 || len(p) > 30 || vacias[p] })
}

// indice: fragmento (2 primeras letras) -> palabra -> documento -> páginas.
// La página 0 representa el título y la descripción.
type indice map[string]map[string]map[int][]int

// agregar exige llamadas en orden ascendente de página para cada documento.
func (ix indice) agregar(doc, pagina int, texto string) {
	for _, t := range terminos(texto) {
		clave := t[:2]
		if ix[clave] == nil {
			ix[clave] = map[string]map[int][]int{}
		}
		if ix[clave][t] == nil {
			ix[clave][t] = map[int][]int{}
		}
		lista := ix[clave][t][doc]
		if len(lista) == 0 || lista[len(lista)-1] != pagina {
			ix[clave][t][doc] = append(lista, pagina)
		}
	}
}
