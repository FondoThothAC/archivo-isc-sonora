package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

var colecciones = []string{"FAOT", "Feria del Libro", "Festival Kino", "Carteleras y agendas",
	"Visual Blog", "Fanzines y revistas", "Otras"}

var (
	reVisual  = regexp.MustCompile(`visual ?blog|\bvb\b`)
	reFeria   = regexp.MustCompile(`feria (del )?libro|\bflh|es tiempo de leer|^\d+ publicaci`)
	reFanzine = regexp.MustCompile(`fanzine|danzine|sed de cine|escena to go|revista`)
	reKino    = regexp.MustCompile(`\bkino\b`)
	reAgenda  = regexp.MustCompile(`cartelera|agenda|culturasonora`)
	reFAOT    = regexp.MustCompile(`faot|fcaot|ortiz tirado|voz de (a)?lamos|\bpalacio\b|\btemplo\b|casa obregon`)
	reInvier  = regexp.MustCompile(`\b(ene|enero|febrero)\b`)
	reSobra   = regexp.MustCompile(`[^a-z0-9]+`)
)

// clasificar adivina la colección; colecciones.csv puede corregirla.
func clasificar(slug, titulo, fecha string) string {
	nombre := strings.TrimSpace(reSobra.ReplaceAllString(plegar(slug), " "))
	todo := nombre + " | " + strings.TrimSpace(reSobra.ReplaceAllString(plegar(titulo), " "))
	switch {
	case reVisual.MatchString(todo):
		return "Visual Blog"
	case reFeria.MatchString(todo) || reFeria.MatchString(nombre):
		return "Feria del Libro"
	case reFanzine.MatchString(todo):
		return "Fanzines y revistas"
	case reKino.MatchString(todo):
		return "Festival Kino"
	case reAgenda.MatchString(todo):
		return "Carteleras y agendas"
	case reFAOT.MatchString(todo):
		return "FAOT"
	}
	// Programas de concierto publicados en temporada de festival.
	if t, err := time.Parse(time.RFC3339, fecha); err == nil &&
		(t.Month() == time.January || (t.Month() == time.February && t.Day() <= 10)) && reInvier.MatchString(todo) {
		return "FAOT"
	}
	return "Otras"
}

func leerCSV(ruta string) ([][]string, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil, fmt.Errorf("abrir %s: %w", ruta, err)
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))))
	r.FieldsPerRecord = -1
	filas, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("leer %s: %w", ruta, err)
	}
	return filas, nil
}

// leerCorrecciones lee colecciones.csv (nombre_en_issuu,coleccion). Es opcional.
func leerCorrecciones(ruta string) (map[string]string, error) {
	filas, err := leerCSV(ruta)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	salida := map[string]string{}
	for i, f := range filas {
		if i == 0 || len(f) < 2 || strings.TrimSpace(f[0]) == "" {
			continue
		}
		col := strings.TrimSpace(f[1])
		pos := slices.IndexFunc(colecciones, func(c string) bool { return plegar(c) == plegar(col) })
		if pos < 0 {
			return nil, fmt.Errorf("%s, fila %d: colección desconocida %q", ruta, i+1, col)
		}
		salida[strings.TrimSpace(f[0])] = colecciones[pos]
	}
	return salida, nil
}

func leerJSON(ruta string, destino any) error {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return fmt.Errorf("abrir %s: %w", ruta, err)
	}
	if err := json.Unmarshal(b, destino); err != nil {
		return fmt.Errorf("interpretar %s: %w", ruta, err)
	}
	return nil
}
