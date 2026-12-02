package main

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func lp(numero int, datos []byte) []byte {
	b := binary.AppendUvarint(nil, uint64(numero<<3|2))
	b = binary.AppendUvarint(b, uint64(len(datos)))
	return append(b, datos...)
}

func entero(numero int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(numero<<3)), v)
}

func capaEjemplo(textos ...string) []byte {
	var raiz []byte
	for i, t := range textos {
		pagina := entero(1, uint64(i+1))
		for _, r := range strings.Split(t, "\n") {
			pagina = append(pagina, lp(4, append(lp(1, []byte(r)), 0x15, 0, 0, 0, 0))...)
		}
		raiz = append(raiz, lp(1, pagina)...)
	}
	return append(raiz, entero(2, 7)...)
}

func TestDecodificarTexto(t *testing.T) {
	buena := capaEjemplo("Sonora, México\nÁlamos", "dos")
	for _, c := range []struct {
		nombre string
		datos  []byte
		pag1   string
		falla  bool
	}{
		{"dos páginas", buena, "Sonora, México\nÁlamos", false},
		{"vacía", nil, "", false},
		{"truncada", buena[:len(buena)-5], "", true},
		{"basura", []byte("<html>no</html>"), "", true},
		{"largo imposible", []byte{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}, "", true},
	} {
		got, err := decodificarTexto(c.datos)
		if (err != nil) != c.falla || got[1] != c.pag1 {
			t.Errorf("%s: %q, %v", c.nombre, got[1], err)
		}
	}
}

func TestTerminos(t *testing.T) {
	for _, c := range []struct {
		entra string
		sale  []string
	}{
		{"  El NIÑO de Álamos  ", []string{"nino", "alamos"}},
		{"cotidia-\nnidad", []string{"cotidianidad"}},
		{"Franco-\nAlemán", []string{"franco", "aleman"}},
		{"México 2013, n.º 5", []string{"mexico", "2013"}},
		{"ópera", []string{"opera"}},
	} {
		if got := terminos(c.entra); !slices.Equal(got, c.sale) {
			t.Errorf("terminos(%q) = %q; esperaba %q", c.entra, got, c.sale)
		}
	}
}

func TestIndice(t *testing.T) {
	ix := indice{}
	ix.agregar(0, 1, "ópera ópera")
	ix.agregar(0, 3, "Ópera")
	ix.agregar(1, 2, "opera")
	got := ix["op"]["opera"]
	if !slices.Equal(got[0], []int{1, 3}) || !slices.Equal(got[1], []int{2}) {
		t.Errorf("índice = %v", got)
	}
}

func TestClasificar(t *testing.T) {
	for _, c := range []struct{ slug, titulo, fecha, quiere string }{
		{"carlos_mal_vb_no._21", "21 Visual Blog / Carlos Mal", "", "Visual Blog"},
		{"01__publicaci_n__to_print", "Publicación Diaria 26 de octubre de 2012", "", "Feria del Libro"},
		{"03__publicacio__n___lunes_28__to_pr", "03 publicación ( lunes 28)", "", "Feria del Libro"},
		{"02_es_tiempo_de_leer_pub_2014", "02 es tiempo de leer pub 2014", "", "Feria del Libro"},
		{"_1fanzine_feria_2021", "Publicación Digital Feria del Libro 2021", "", "Feria del Libro"},
		{"_1_fanzine_udpd_2018", "#1 fanzine udpd 2018", "", "Fanzines y revistas"},
		{"_1__sed_de_cine_color", "# 1  SED DE CINE", "", "Fanzines y revistas"},
		{"programa_festival_kino_2013", "Programa", "", "Festival Kino"},
		{"cartelera-marzo-2017", "Cartelera 20 al 26", "", "Carteleras y agendas"},
		{"_1__la_voz_de___lamos_listo_2015", "La Voz de Álamos, 23 de enero", "", "FAOT"},
		{"8___casa_obrego__n___viernes_26._pr", "8) casa obregón : viernes 26", "", "FAOT"},
		{"1_febrero__joyce_el_khoury", "1 de febrero, Joyce el Khoury", "2013-02-01T00:00:00.000Z", "FAOT"},
		{"biplano2", "El avión Sonora en Guaymas", "2020-06-01T00:00:00.000Z", "Otras"},
	} {
		if got := clasificar(c.slug, c.titulo, c.fecha); got != c.quiere {
			t.Errorf("clasificar(%q) = %q; esperaba %q", c.slug, got, c.quiere)
		}
	}
}

func TestCorrecciones(t *testing.T) {
	dir := t.TempDir()
	if m, err := leerCorrecciones(filepath.Join(dir, "no-existe.csv")); err != nil || len(m) != 0 {
		t.Fatalf("archivo opcional: %v %v", m, err)
	}
	for _, c := range []struct {
		contenido, quiere string
		falla             bool
	}{
		{"nombre,coleccion\nx, faot \n", "FAOT", false},
		{"nombre,coleccion\nx,Inventada\n", "", true},
	} {
		ruta := filepath.Join(dir, "c.csv")
		if err := os.WriteFile(ruta, []byte(c.contenido), 0o644); err != nil {
			t.Fatal(err)
		}
		m, err := leerCorrecciones(ruta)
		if (err != nil) != c.falla || m["x"] != c.quiere {
			t.Errorf("%q: %v %v", c.contenido, m, err)
		}
	}
}

func TestElegirTexto(t *testing.T) {
	largo := strings.Repeat("palabra ", 20)
	for _, c := range []struct {
		nombre, original, reconocido, quiere, origen string
		llamadas                                     int
	}{
		{"original suficiente", largo, "x", largo, "original", 0},
		{"usa OCR", "", "Casa de la Cultura\n\n", "Casa de la Cultura", "ocr", 1},
		{"OCR peor", "Ludoteca", "L", "Ludoteca", "original", 1},
		{"nada", "", "  ", "", "ninguno", 1},
	} {
		llamadas := 0
		ocr := func(context.Context, string) (string, error) { llamadas++; return c.reconocido, nil }
		cache := filepath.Join(t.TempDir(), "o.txt")
		for range 2 { // la segunda vuelta debe usar lo guardado
			texto, origen, err := elegirTexto(context.Background(), c.original, "img.jpg", cache, ocr)
			if err != nil || texto != c.quiere || origen != c.origen {
				t.Errorf("%s: %q %q %v", c.nombre, texto, origen, err)
			}
		}
		if llamadas != c.llamadas {
			t.Errorf("%s: %d llamadas; esperaba %d", c.nombre, llamadas, c.llamadas)
		}
	}
	falla := func(context.Context, string) (string, error) { return "", errors.New("sin tesseract") }
	cache := filepath.Join(t.TempDir(), "o.txt")
	if _, _, err := elegirTexto(context.Background(), "", "img.jpg", cache, falla); err == nil {
		t.Error("esperaba error")
	}
	if _, err := os.Stat(cache); err == nil {
		t.Error("un fallo no debe quedar guardado")
	}
}

func guardarJPEG(t *testing.T, ruta string, ancho, alto int) {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, ancho, alto))
	img.Set(0, 0, color.White)
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatal(err)
	}
}

func TestReducir(t *testing.T) {
	for _, c := range []struct{ w, h, ancho, qw, qh int }{
		{978, 1500, 360, 360, 552}, {100, 50, 360, 100, 50}, {2000, 1, 360, 360, 1},
	} {
		got, err := reducir(image.NewGray(image.Rect(0, 0, c.w, c.h)), c.ancho)
		if err != nil || got.Bounds().Dx() != c.qw || got.Bounds().Dy() != c.qh {
			t.Errorf("reducir(%dx%d) = %v, %v", c.w, c.h, got.Bounds(), err)
		}
	}
	dañada := filepath.Join(t.TempDir(), "d.jpg")
	if err := os.WriteFile(dañada, []byte("no es imagen"), 0o644); err != nil {
		t.Fatal(err)
	}
	if crearMiniatura(dañada, dañada+".mini") == nil {
		t.Error("una imagen dañada debe devolver error")
	}
}

func TestGenerar(t *testing.T) {
	base := t.TempDir()
	poner := func(ruta string, b []byte) {
		t.Helper()
		if err := escribir(filepath.Join(base, ruta), b); err != nil {
			t.Fatal(err)
		}
	}
	poner("inventario_publicaciones.csv", []byte("\xef\xbb\xbfn,c,p,u,url,wb\nuno,1,a,b,https://x/uno,https://w/uno\nperdida,1,a,b,https://x/p,https://w/p\n"))
	poner("original/uno/datos.json", []byte(`{"titulo":"# Cartelera","paginas":2,"fecha":"2013-05-01T00:00:00.000Z"}`))
	poner("original/uno/capas/texto.bin", capaEjemplo(strings.Repeat("Hermosillo ", 12), "zarzuela"))
	guardarJPEG(t, filepath.Join(base, "original/uno/paginas/pagina_0001.jpg"), 600, 900)

	for range 2 { // regenerar debe funcionar sobre lo ya generado
		r, err := generar(context.Background(), opciones{base: base})
		if err != nil || r.publicaciones != 2 || r.faltantes != 1 || r.avisos != 0 {
			t.Fatalf("generar = %+v, %v", r, err)
		}
	}
	for _, ruta := range []string{"ABRIR_ARCHIVO.html", "visor/app.js", "visor/miniaturas/uno.jpg",
		"visor/datos/indice/i_za.js", "visor/datos/publicaciones/perdida.js",
		"visor/fichas/uno.html", "sitemap.xml"} {
		if _, err := os.Stat(filepath.Join(base, ruta)); err != nil {
			t.Errorf("falta %s", ruta)
		}
	}
	fichaHTML, err := os.ReadFile(filepath.Join(base, "visor/fichas/uno.html"))
	if err != nil || !strings.Contains(string(fichaHTML), "Hermosillo") || !strings.Contains(string(fichaHTML), "../../index.html#/leer/uno/1") {
		t.Errorf("ficha HTML inesperada: %v", err)
	}
	cat, err := os.ReadFile(filepath.Join(base, "visor/datos/catalogo.js"))
	if err != nil || !strings.Contains(string(cat), `"titulo":"Cartelera"`) || !strings.Contains(string(cat), `"faltan":[2]`) {
		t.Errorf("catálogo inesperado: %s %v", cat, err)
	}
}

func TestGenerarRechazaNombreDesconocido(t *testing.T) {
	base := t.TempDir()
	if err := escribir(filepath.Join(base, "inventario_publicaciones.csv"), []byte("n,c,p,u,url,wb\nuno,1,a,b,x,w\n")); err != nil {
		t.Fatal(err)
	}
	_, err := generar(context.Background(), opciones{base: base, solo: map[string]bool{"uno": true, "mal_escrito": true}})
	if err == nil || !strings.Contains(err.Error(), "mal_escrito") {
		t.Errorf("esperaba error que nombre el desconocido, obtuve %v", err)
	}
}

func TestGenerarNoBorraCarpetasAjenas(t *testing.T) {
	base := t.TempDir()
	if err := escribir(filepath.Join(base, "inventario_publicaciones.csv"), []byte("a\n")); err != nil {
		t.Fatal(err)
	}
	ajeno := filepath.Join(base, "visor", "mio.txt")
	if err := escribir(ajeno, []byte("no borrar")); err != nil {
		t.Fatal(err)
	}
	if _, err := generar(context.Background(), opciones{base: base}); err == nil {
		t.Error("esperaba que se negara")
	}
	if _, err := os.Stat(ajeno); err != nil {
		t.Error("se borró un archivo ajeno")
	}
}

// Sin reconocedor (modo rápido) debe aprovecharse el OCR que ya estaba hecho.
func TestElegirTextoUsaOCRGuardadoSinReconocedor(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "o.txt")
	if err := os.WriteFile(cache, []byte("Casa de la Cultura\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	texto, origen, err := elegirTexto(context.Background(), "", "img.jpg", cache, nil)
	if err != nil || texto != "Casa de la Cultura" || origen != "ocr" {
		t.Errorf("= %q %q %v", texto, origen, err)
	}
	texto, origen, err = elegirTexto(context.Background(), "", "img.jpg", cache+".no", nil)
	if err != nil || texto != "" || origen != "ninguno" {
		t.Errorf("sin nada guardado = %q %q %v", texto, origen, err)
	}
}

func TestEtiquetasYRelacionadas(t *testing.T) {
	docs := []docTexto{
		{carpeta: "a", coleccion: "FAOT", texto: "Ópera zarzuela belcanto zarzuela Álamos"},
		{carpeta: "b", coleccion: "FAOT", texto: "Zarzuela soprano tenor ópera"},
		{carpeta: "c", coleccion: "Fanzines y revistas", texto: "Poesía literatura cuento narrativa"},
		{carpeta: "d", coleccion: "Fanzines y revistas", texto: "Poesía ensayo narrativa crónica"},
		{carpeta: "e", coleccion: "Visual Blog", texto: "Fotografía retrato galería exposición"},
	}
	etqs, rels, pops := calcularEtiquetasYRelacionadas(docs)
	if len(etqs) != 5 || len(rels) != 5 {
		t.Fatalf("tamaño inesperado: %d %d", len(etqs), len(rels))
	}
	if !slices.Contains(etqs[0], "zarzuela") {
		t.Errorf("esperaba etiqueta 'zarzuela' en doc 0, obtuve %v", etqs[0])
	}
	if len(rels[0]) == 0 || rels[0][0] != "b" {
		t.Errorf("esperaba relacionada 'b' para doc 0, obtuve %v", rels[0])
	}
	if len(rels[2]) == 0 || rels[2][0] != "d" {
		t.Errorf("esperaba relacionada 'd' para doc 2, obtuve %v", rels[2])
	}
	if len(pops) == 0 {
		t.Error("esperaba etiquetas populares no vacías")
	}
}
