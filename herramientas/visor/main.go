// Generador del visor: lee original/ (sin modificarlo) y produce un sitio que
// se abre con doble clic. Todo lo que escribe se puede borrar y regenerar.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

//go:embed web/index.html web/estilos.css web/buscar.js web/app.js web/img/logo-sonora.svg web/img/pleca-sonora.svg
var sitio embed.FS

const marca = "generado-por-visor.txt"

type ficha struct {
	Carpeta      string   `json:"carpeta"`
	Slug         string   `json:"slug"`
	Titulo       string   `json:"titulo"`
	Descripcion  string   `json:"descripcion"`
	Fecha        string   `json:"fecha"`
	Anio         string   `json:"anio"`
	Coleccion    string   `json:"coleccion"`
	Paginas      int      `json:"paginas"`
	Faltan       []int    `json:"faltan"`
	Portada      string   `json:"portada"`
	Issuu        string   `json:"issuu"`
	Wayback      string   `json:"wayback"`
	PubID        string   `json:"publicationId"`
	RevID        string   `json:"revisionId"`
	Etiquetas    []string `json:"etiquetas,omitempty"`
	Relacionadas []string `json:"relacionadas,omitempty"`
}

type hoja struct {
	N      int    `json:"n"`
	Texto  string `json:"texto"`
	Origen string `json:"origen"`
}

func escribir(ruta string, datos []byte) error {
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return fmt.Errorf("crear carpeta: %w", err)
	}
	if err := os.WriteFile(ruta+".part", datos, 0o644); err != nil {
		return fmt.Errorf("escribir %s: %w", ruta, err)
	}
	if err := os.Rename(ruta+".part", ruta); err != nil {
		return fmt.Errorf("renombrar %s: %w", ruta, err)
	}
	return nil
}

// escribirDatos guarda JSON como script: con file:// el navegador no permite fetch.
func escribirDatos(ruta, tipo, clave string, v any) error {
	j, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("convertir %s: %w", tipo, err)
	}
	k, err := json.Marshal(clave)
	if err != nil {
		return fmt.Errorf("convertir clave: %w", err)
	}
	return escribir(ruta, fmt.Appendf(nil, "ARCHIVO.recibir(%q,%s,%s);\n", tipo, k, j))
}

func nombreCarpeta(slug string) string {
	limpio := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, slug)
	if r := strings.TrimRight(limpio, ". "); r != limpio {
		return r + "_"
	}
	return limpio
}

type opciones struct {
	base string
	solo map[string]bool
	ocr  reconocedor
}

type resumen struct {
	publicaciones, paginas, faltantes, original, ocr, sinTexto, avisos int
}

func generar(ctx context.Context, op opciones) (resumen, error) {
	var res resumen
	filas, err := leerCSV(filepath.Join(op.base, "inventario_publicaciones.csv"))
	if err != nil {
		return res, err
	}
	correcciones, err := leerCorrecciones(filepath.Join(op.base, "colecciones.csv"))
	if err != nil {
		return res, err
	}
	conocidos := map[string]bool{}
	for _, f := range filas {
		if len(f) > 0 {
			conocidos[f[0]] = true
		}
	}
	for s := range op.solo {
		if !conocidos[s] {
			return res, fmt.Errorf("no está en el inventario: %q", s)
		}
	}
	final, nuevo := filepath.Join(op.base, "visor"), filepath.Join(op.base, "visor.nuevo")
	// Solo se reemplazan carpetas que este programa creó.
	for _, d := range []string{final, nuevo} {
		if _, err := os.Stat(d); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, marca)); err != nil {
			return res, fmt.Errorf("%s existe y no la creó este programa; muévela antes de generar", d)
		}
	}
	if err := os.RemoveAll(nuevo); err != nil {
		return res, fmt.Errorf("limpiar %s: %w", nuevo, err)
	}
	if err := escribir(filepath.Join(nuevo, marca), []byte("Carpeta derivada. Se puede borrar y regenerar.\n")); err != nil {
		return res, err
	}

	fichas := []ficha{}
	hojasPorDoc := [][]hoja{}
	textosDocs := []docTexto{}
	ix := indice{}
	for i, f := range filas {
		if i == 0 || len(f) < 6 || (op.solo != nil && !op.solo[f[0]]) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return res, err
		}
		slug := f[0]
		carpeta := nombreCarpeta(slug)
		dir := filepath.Join(op.base, "original", carpeta)
		x := ficha{Carpeta: carpeta, Slug: slug, Titulo: slug, Faltan: []int{}, Issuu: f[4], Wayback: f[5]}
		var m struct {
			Titulo      string `json:"titulo"`
			Descripcion string `json:"descripcion"`
			Fecha       string `json:"fecha"`
			PubID       string `json:"publicationId"`
			RevID       string `json:"revisionId"`
			Paginas     int    `json:"paginas"`
		}
		err := leerJSON(filepath.Join(dir, "datos.json"), &m)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("aviso: %v", err)
			res.avisos++
		}
		if err == nil {
			x.Descripcion, x.Fecha, x.PubID, x.RevID, x.Paginas = m.Descripcion, m.Fecha, m.PubID, m.RevID, m.Paginas
			if t := strings.TrimSpace(strings.TrimLeft(m.Titulo, "# ")); t != "" {
				x.Titulo = t
			}
		}
		if len(x.Fecha) >= 4 {
			x.Anio = x.Fecha[:4]
		}
		x.Coleccion = clasificar(slug, x.Titulo, x.Fecha)
		if c, ok := correcciones[slug]; ok {
			x.Coleccion = c
		}

		originales := map[int]string{}
		if b, err := os.ReadFile(filepath.Join(dir, "capas", "texto.bin")); err == nil {
			if t, errT := decodificarTexto(b); errT != nil {
				log.Printf("aviso: %s: %v", slug, errT)
				res.avisos++
			} else {
				originales = t
			}
		}
		doc := len(fichas)
		ix.agregar(doc, 0, x.Titulo+"\n"+x.Descripcion)
		var acum strings.Builder
		acum.WriteString(x.Titulo)
		acum.WriteByte('\n')
		acum.WriteString(x.Descripcion)
		hojas := []hoja{}
		for n := 1; n <= x.Paginas; n++ {
			nombre := fmt.Sprintf("pagina_%04d", n)
			imagen := filepath.Join(dir, "paginas", nombre+".jpg")
			if info, err := os.Stat(imagen); err != nil || info.Size() == 0 {
				x.Faltan = append(x.Faltan, n)
				imagen = ""
				res.faltantes++
			} else if x.Portada == "" {
				mini := "miniaturas/" + carpeta + ".jpg"
				if err := crearMiniatura(imagen, filepath.Join(nuevo, mini)); err != nil {
					log.Printf("aviso: %v", err)
					res.avisos++
				} else {
					x.Portada = "visor/" + mini
				}
			}
			texto, origen, err := elegirTexto(ctx, originales[n], imagen,
				filepath.Join(op.base, "ocr", carpeta, nombre+".txt"), op.ocr)
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			if err != nil {
				log.Printf("aviso: %s página %d: %v", slug, n, err)
				res.avisos++
			}
			switch origen {
			case "original":
				res.original++
			case "ocr":
				res.ocr++
			default:
				res.sinTexto++
			}
			hojas = append(hojas, hoja{n, texto, origen})
			ix.agregar(doc, n, texto)
			if texto != "" {
				acum.WriteByte('\n')
				acum.WriteString(texto)
			}
		}
		res.publicaciones++
		res.paginas += x.Paginas
		if err := escribirDatos(filepath.Join(nuevo, "datos", "publicaciones", carpeta+".js"), "publicacion", carpeta, hojas); err != nil {
			return res, err
		}
		fichas = append(fichas, x)
		hojasPorDoc = append(hojasPorDoc, hojas)
		textosDocs = append(textosDocs, docTexto{carpeta: carpeta, coleccion: x.Coleccion, texto: acum.String()})
		log.Printf("[%d] %s (%d páginas)", res.publicaciones, slug, x.Paginas)
	}
	if len(fichas) == 0 {
		return res, errors.New("no hay publicaciones que generar")
	}

	etiquetasDoc, relacionadasDoc, etiquetasPopulares := calcularEtiquetasYRelacionadas(textosDocs)
	for i := range fichas {
		fichas[i].Etiquetas = etiquetasDoc[i]
		fichas[i].Relacionadas = relacionadasDoc[i]
	}

	fragmentos := []string{}
	for clave, palabras := range ix {
		fragmentos = append(fragmentos, clave)
		if err := escribirDatos(filepath.Join(nuevo, "datos", "indice", "i_"+clave+".js"), "indice", clave, palabras); err != nil {
			return res, err
		}
	}
	slices.Sort(fragmentos)
	catalogo := map[string]any{
		"generado": time.Now().Format("2006-01-02"), "colecciones": colecciones,
		"publicaciones": fichas, "fragmentos": fragmentos, "totalInventario": len(filas) - 1,
		"etiquetas": etiquetasPopulares,
	}
	if err := escribirDatos(filepath.Join(nuevo, "datos", "catalogo.js"), "catalogo", "", catalogo); err != nil {
		return res, err
	}
	if err := escribirFichasYSitemap(op.base, nuevo, fichas, hojasPorDoc, time.Now().Format("2006-01-02")); err != nil {
		return res, err
	}
	for _, nombre := range []string{"index.html", "estilos.css", "buscar.js", "app.js", "img/logo-sonora.svg", "img/pleca-sonora.svg"} {
		b, err := sitio.ReadFile("web/" + nombre)
		if err != nil {
			return res, fmt.Errorf("leer plantilla: %w", err)
		}
		destino := filepath.Join(nuevo, nombre)
		if nombre == "index.html" {
			destino = filepath.Join(op.base, "ABRIR_ARCHIVO.html")
		}
		if err := escribir(destino, b); err != nil {
			return res, err
		}
	}
	if err := os.RemoveAll(final); err != nil {
		return res, fmt.Errorf("quitar visor anterior: %w", err)
	}
	if err := os.Rename(nuevo, final); err != nil {
		return res, fmt.Errorf("publicar visor: %w", err)
	}
	return res, nil
}

func main() {
	base := flag.String("base", "", "carpeta del archivo")
	solo := flag.String("solo", "", "publicaciones concretas, separadas por comas")
	sinOCR := flag.Bool("sin-ocr", false, "no reconocer texto en imágenes")
	flag.Parse()
	if *base == "" {
		log.Fatal("falta -base")
	}
	op := opciones{base: *base, ocr: tesseract}
	if *sinOCR {
		op.ocr = nil
	}
	if *solo != "" {
		op.solo = map[string]bool{}
		for _, s := range strings.Split(*solo, ",") {
			op.solo[strings.TrimSpace(s)] = true
		}
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()
	inicio := time.Now()
	r, err := generar(ctx, op)
	if err != nil {
		log.Fatalf("no se generó el visor: %v", err)
	}
	log.Printf("Listo en %s: %d publicaciones, %d páginas (%d sin imagen). Texto: %d original, %d OCR, %d sin texto. Avisos: %d",
		time.Since(inicio).Round(time.Second), r.publicaciones, r.paginas, r.faltantes, r.original, r.ocr, r.sinTexto, r.avisos)
}
