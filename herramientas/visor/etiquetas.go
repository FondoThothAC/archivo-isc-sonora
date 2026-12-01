package main

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Palabras frecuentes del ámbito editorial/institucional que no aportan valor
// como etiqueta temática o nombre propio.
var ruidoEtiquetas = map[string]bool{
	"abril": true, "agosto": true, "algunos": true, "antes": true, "ano": true, "anos": true,
	"cada": true, "como": true, "con": true, "cual": true, "cuando": true, "cultura": true,
	"cultural": true, "culturales": true, "desde": true, "despues": true, "dia": true, "dias": true,
	"diciembre": true, "donde": true, "enero": true, "entonces": true, "entre": true, "entrada": true,
	"esta": true, "estado": true, "estan": true, "estas": true, "este": true, "esto": true,
	"estos": true, "febrero": true, "fecha": true, "folio": true, "general": true, "gobierno": true,
	"gratis": true, "gratuita": true, "gratuito": true, "hacer": true, "hasta": true, "hora": true,
	"horas": true, "http": true, "https": true, "informacion": true, "instituto": true, "isc": true,
	"issuu": true, "jueves": true, "julio": true, "junio": true, "libre": true, "lugar": true,
	"lunes": true, "martes": true, "marzo": true, "mas": true, "mayo": true, "mes": true,
	"meses": true, "miercoles": true, "mismo": true, "mucho": true, "muy": true, "nada": true,
	"noviembre": true, "nuestro": true, "nuestra": true, "octubre": true, "otra": true, "otras": true,
	"otro": true, "otros": true, "pagina": true, "paginas": true, "para": true, "parte": true,
	"pero": true, "puede": true, "pueden": true, "quien": true, "sabado": true, "septiembre": true,
	"sera": true, "sido": true, "siempre": true, "sobre": true, "solo": true, "sonora": true,
	"sonorense": true, "sus": true, "tambien": true, "tener": true, "tiene": true, "tienen": true,
	"toda": true, "todas": true, "todo": true, "todos": true, "viernes": true, "www": true,
}

type docTexto struct {
	carpeta   string
	coleccion string
	texto     string
}

type etiquetaConteo struct {
	Nombre string `json:"nombre"`
	Total  int    `json:"total"`
}

// esNumeroPuro indica si una cadena contiene solo dígitos.
func esNumeroPuro(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

// palabrasLegibles extrae pares (formaPlegada, formaVisible) desde un texto,
// filtrando palabras cortas, números puros y términos de ruido.
func palabrasLegibles(s string) [][2]string {
	limpio := reCorte.ReplaceAllString(s, "$1$2")
	crudos := strings.FieldsFunc(limpio, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var salida [][2]string
	for _, orig := range crudos {
		p := plegar(orig)
		if len(p) < 4 || len(p) > 28 || vacias[p] || ruidoEtiquetas[p] || esNumeroPuro(p) {
			continue
		}
		// Evita ruido OCR con mezcla extraña de dígitos y letras (ej. "0a1x").
		tieneDigito := false
		for _, r := range p {
			if r >= '0' && r <= '9' {
				tieneDigito = true
				break
			}
		}
		if tieneDigito {
			continue
		}
		salida = append(salida, [2]string{p, strings.ToLower(orig)})
	}
	return salida
}

// calcularEtiquetasYRelacionadas asigna hasta 6 etiquetas TF-IDF y hasta 4
// publicaciones relacionadas por cada documento.
func calcularEtiquetasYRelacionadas(docs []docTexto) (etiquetasDoc [][]string, relacionadasDoc [][]string, populares []etiquetaConteo) {
	n := len(docs)
	etiquetasDoc = make([][]string, n)
	relacionadasDoc = make([][]string, n)
	if n == 0 {
		return etiquetasDoc, relacionadasDoc, nil
	}

	tfDocs := make([]map[string]int, n)
	formasDoc := make([]map[string]map[string]int, n)
	df := map[string]int{}

	for i, d := range docs {
		tf := map[string]int{}
		formas := map[string]map[string]int{}
		vistos := map[string]bool{}
		for _, par := range palabrasLegibles(d.texto) {
			clave, vis := par[0], par[1]
			tf[clave]++
			if formas[clave] == nil {
				formas[clave] = map[string]int{}
			}
			formas[clave][vis]++
			if !vistos[clave] {
				df[clave]++
				vistos[clave] = true
			}
		}
		tfDocs[i] = tf
		formasDoc[i] = formas
	}

	maxDF := max(2, int(float64(n)*0.45))
	conteoGlobal := map[string]int{}
	formaGlobal := map[string]map[string]int{}
	etiquetasPlegadas := make([]map[string]float64, n)

	for i := range docs {
		type candidato struct {
			clave   string
			puntaje float64
		}
		var lista []candidato
		for clave, freq := range tfDocs[i] {
			docFreq := df[clave]
			if n >= 5 && (docFreq < 2 || docFreq > maxDF) {
				continue
			}
			idf := math.Log(float64(n+1)/float64(docFreq+1)) + 1.0
			puntaje := (1.0 + math.Log(float64(freq))) * idf
			lista = append(lista, candidato{clave, puntaje})
		}
		// Respaldo si el documento es muy corto y no alcanzó df >= 2.
		if len(lista) == 0 {
			for clave, freq := range tfDocs[i] {
				lista = append(lista, candidato{clave, float64(freq)})
			}
		}
		slices.SortFunc(lista, func(a, b candidato) int {
			if c := cmp.Compare(b.puntaje, a.puntaje); c != 0 {
				return c
			}
			return cmp.Compare(a.clave, b.clave)
		})
		limite := min(6, len(lista))
		etiquetasPlegadas[i] = map[string]float64{}
		for _, c := range lista[:limite] {
			etiquetasPlegadas[i][c.clave] = c.puntaje
			vis := mejorForma(formasDoc[i][c.clave], c.clave)
			etiquetasDoc[i] = append(etiquetasDoc[i], vis)
			conteoGlobal[c.clave]++
			if formaGlobal[c.clave] == nil {
				formaGlobal[c.clave] = map[string]int{}
			}
			formaGlobal[c.clave][vis]++
		}
	}

	// Calcula publicaciones relacionadas por etiquetas compartidas + misma colección.
	for i := range docs {
		type parRel struct {
			idx     int
			puntaje float64
		}
		var candidatos []parRel
		for j := range docs {
			if i == j {
				continue
			}
			var score float64
			for etq, peso := range etiquetasPlegadas[i] {
				if _, ok := etiquetasPlegadas[j][etq]; ok {
					score += peso + 2.0
				}
			}
			if score == 0 && docs[i].coleccion == docs[j].coleccion {
				score = 0.5
			}
			if docs[i].coleccion == docs[j].coleccion && score > 0.5 {
				score += 1.0
			}
			if score > 0 {
				candidatos = append(candidatos, parRel{j, score})
			}
		}
		slices.SortFunc(candidatos, func(a, b parRel) int {
			if c := cmp.Compare(b.puntaje, a.puntaje); c != 0 {
				return c
			}
			return cmp.Compare(a.idx, b.idx)
		})
		limite := min(4, len(candidatos))
		for _, c := range candidatos[:limite] {
			relacionadasDoc[i] = append(relacionadasDoc[i], docs[c.idx].carpeta)
		}
	}

	for clave, total := range conteoGlobal {
		if total < 2 && n >= 10 {
			continue
		}
		populares = append(populares, etiquetaConteo{
			Nombre: mejorForma(formaGlobal[clave], clave),
			Total:  total,
		})
	}
	slices.SortFunc(populares, func(a, b etiquetaConteo) int {
		if c := cmp.Compare(b.Total, a.Total); c != 0 {
			return c
		}
		return cmp.Compare(a.Nombre, b.Nombre)
	})
	if len(populares) > 40 {
		populares = populares[:40]
	}
	return etiquetasDoc, relacionadasDoc, populares
}

func mejorForma(conteos map[string]int, respaldo string) string {
	mejor := respaldo
	maxN := -1
	for forma, n := range conteos {
		if n > maxN || (n == maxN && forma < mejor) {
			mejor = forma
			maxN = n
		}
	}
	return mejor
}
