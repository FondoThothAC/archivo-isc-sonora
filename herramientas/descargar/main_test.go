package main

import (
	"bytes"
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNombreCarpeta(t *testing.T) {
	for _, c := range []struct{ entra, sale string }{
		{"programa_faot_2019", "programa_faot_2019"},
		{"palacio_20.", "palacio_20_"},
		{"a/b:c", "a_b_c"},
		{"www.festival.gob.mx", "www.festival.gob.mx"},
	} {
		if got := nombreCarpeta(c.entra); got != c.sale {
			t.Errorf("nombreCarpeta(%q) = %q; esperaba %q", c.entra, got, c.sale)
		}
	}
}

func TestElegirCapturas(t *testing.T) {
	for _, c := range []struct {
		entra string
		sale  []string
	}{
		{"", nil},
		{"1 200\n2 403\n3 -", []string{"3", "1"}},
		{"1 200\n2 200\n3 200\n4 200", []string{"4", "3", "2"}},
		{"<html>fuera de línea</html>", nil},
	} {
		if got := elegirCapturas(c.entra); !slices.Equal(got, c.sale) {
			t.Errorf("elegirCapturas(%q) = %v; esperaba %v", c.entra, got, c.sale)
		}
	}
}

func TestLeerMetadatos(t *testing.T) {
	crudo := `{"initialDocumentData":{"document":{"title":"Cartelera \"A\"","publicationId":"abc","revisionId":"123","pageCount":4}}}`
	pagina := []byte(`<script data-json="{}"></script><script data-json="` + html.EscapeString(crudo) + `"></script>`)
	m, ok := leerHTML(pagina)
	if !ok || m.Titulo != `Cartelera "A"` || m.Paginas != 4 || m.PubID != "abc" {
		t.Fatalf("leerHTML = %+v, %v", m, ok)
	}
	if _, ok := leerHTML([]byte("<html></html>")); ok {
		t.Error("una página sin datos no debe aceptarse")
	}
	r, ok := leerReader3([]byte(`{"document":{"publicationId":"abc","revisionId":"1","pages":[{"width":1,"height":2},{}]}}`))
	if !ok || r.Paginas != 2 {
		t.Errorf("leerReader3 = %+v, %v", r, ok)
	}
}

func TestValidadores(t *testing.T) {
	bueno := append(append([]byte{0xFF, 0xD8}, bytes.Repeat([]byte{1}, 200)...), 0xFF, 0xD9)
	for _, c := range []struct {
		nombre string
		datos  []byte
		jpeg   bool
	}{
		{"completo", bueno, true},
		{"cortado", bueno[:150], false},
		{"html", []byte("<html>error</html>"), false},
	} {
		if got := esJPEG(c.datos); got != c.jpeg {
			t.Errorf("%s: esJPEG = %v", c.nombre, got)
		}
	}
	if esBinario([]byte("<!DOCTYPE html>")) || !esBinario([]byte{0x0a, 0xe3}) {
		t.Error("esBinario no distingue HTML de binario")
	}
}

func TestPedir(t *testing.T) {
	for _, c := range []struct {
		nombre  string
		codigos []int
		falla   error
		visitas int
	}{
		{"éxito", []int{200}, nil, 1},
		{"reintenta tras 429", []int{429, 503, 200}, nil, 3},
		{"no archivado no reintenta", []int{404}, errNoArchivado, 1},
	} {
		visitas := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.codigos[visitas])
			visitas++
		}))
		cl := &cliente{http: srv.Client(), dormir: func(context.Context, time.Duration) error { return nil }}
		_, err := cl.pedir(context.Background(), srv.URL)
		srv.Close()
		if !errors.Is(err, c.falla) || visitas != c.visitas {
			t.Errorf("%s: err=%v visitas=%d", c.nombre, err, visitas)
		}
	}
}

func TestBajarUsaOtraCaptura(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/cdx/"):
			w.Write([]byte("999 200\n"))
		case strings.HasPrefix(r.URL.Path, "/web/999id_/"):
			w.Write([]byte("bueno"))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer srv.Close()
	cl := &cliente{http: srv.Client(), archivo: srv.URL, dormir: func(context.Context, time.Duration) error { return nil }}
	got, err := cl.bajar(context.Background(), "111", "https://ejemplo.test/a", esBinario)
	if err != nil || string(got) != "bueno" {
		t.Fatalf("bajar = %q, %v", got, err)
	}
}

func TestFiltrar(t *testing.T) {
	lista := []publicacion{{Slug: "a"}, {Slug: "b"}}
	for _, c := range []struct {
		solo   string
		quedan int
		falla  bool
	}{{"", 2, false}, {"b", 1, false}, {"a, b", 2, false}, {"zz", 0, true}} {
		got, err := filtrar(lista, c.solo)
		if (err != nil) != c.falla || len(got) != c.quedan {
			t.Errorf("filtrar(%q) = %v, %v", c.solo, got, err)
		}
	}
}

// Una captura dañada del archivo accesorio (503 permanente) no debe bloquear
// una publicación cuya página principal ya dio los metadatos.
func TestAccesorioDanadoNoBloquea(t *testing.T) {
	crudo := `{"initialDocumentData":{"document":{"title":"T","publicationId":"abc","revisionId":"123","pageCount":2}}}`
	accesorio := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "reader3") {
			accesorio++
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`<script data-json="` + html.EscapeString(crudo) + `"></script>`))
	}))
	defer srv.Close()
	cl := &cliente{http: srv.Client(), archivo: srv.URL, dormir: func(context.Context, time.Duration) error { return nil }}
	m, err := cl.obtenerMetadatos(context.Background(), publicacion{Slug: "x", MarcaTiempo: "1"}, t.TempDir())
	if err != nil || m.Paginas != 2 {
		t.Fatalf("obtenerMetadatos = %+v, %v", m, err)
	}
	if accesorio != intentosAccesorio {
		t.Errorf("pidió el accesorio %d veces; esperaba %d", accesorio, intentosAccesorio)
	}
}
