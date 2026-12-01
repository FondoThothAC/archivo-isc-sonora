// Descargador del archivo de publicaciones desde Wayback Machine.
// Guarda los originales sin modificarlos. Se puede interrumpir y volver a correr:
// lo que ya está completo no se vuelve a pedir.
package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	agente       = "descargador-archivo-cultural/1.0"
	maxBytes     = 64 << 20
	minLibre     = 2 << 30
	maxIntentos  = 8
	maxCandidato = 3
	// intentosAccesorio: reintentos para un archivo del que se puede prescindir.
	intentosAccesorio = 2
)

var errNoArchivado = errors.New("no está en el archivo")

type publicacion struct {
	Slug, MarcaTiempo, URLArchivo string
}

type metadatos struct {
	Slug        string       `json:"slug"`
	Titulo      string       `json:"titulo"`
	Descripcion string       `json:"descripcion"`
	Fecha       string       `json:"fecha"`
	PubID       string       `json:"publicationId"`
	RevID       string       `json:"revisionId"`
	Paginas     int          `json:"paginas"`
	Tamanos     []tamanoHoja `json:"tamanos,omitempty"`
	Origen      string       `json:"origenMetadatos"`
}

type tamanoHoja struct {
	Ancho int `json:"width"`
	Alto  int `json:"height"`
}

type estado struct {
	Completa           bool   `json:"imagenesCompletas"`
	CapasRevisadas     bool   `json:"capasRevisadas"`
	ImagenesFaltantes  []int  `json:"imagenesFaltantes"`
	CapasFaltantes     []int  `json:"capasFaltantes"`
	SinTextoArchivado  bool   `json:"sinTextoArchivado"`
	Actualizado        string `json:"actualizado"`
	MetadatosFaltantes bool   `json:"metadatosFaltantes"`
}

type cliente struct {
	http    *http.Client
	archivo string // raíz del servicio, configurable en pruebas
	pausa   time.Duration
	// intentos limita los reintentos; 0 usa maxIntentos.
	intentos int
	dormir   func(context.Context, time.Duration) error
}

func dormir(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// pedir hace un GET cortés: pausa entre peticiones y espera creciente si el
// archivo pide calma o deja de responder. 403 y 404 significan "no disponible".
func (c *cliente) pedir(ctx context.Context, url string) ([]byte, error) {
	var ultimo error
	limite := maxIntentos
	if c.intentos > 0 {
		limite = c.intentos
	}
	for intento := 0; intento < limite; intento++ {
		if err := c.dormir(ctx, c.pausa); err != nil {
			return nil, err
		}
		cuerpo, codigo, espera, err := c.una(ctx, url)
		switch {
		case err == nil && codigo == http.StatusOK:
			return cuerpo, nil
		case err == nil && (codigo == http.StatusNotFound || codigo == http.StatusForbidden):
			return nil, errNoArchivado
		case err != nil:
			ultimo = err
		default:
			ultimo = fmt.Errorf("respuesta HTTP %d", codigo)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if intento == limite-1 {
			break
		}
		retraso := min(15*time.Second<<intento, 10*time.Minute)
		retraso = max(retraso, espera)
		log.Printf("  el archivo no respondió bien (%v); espero %s: %s", ultimo, retraso, url)
		if err := c.dormir(ctx, retraso); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("sin éxito tras %d intentos: %w", limite, ultimo)
}

func (c *cliente) una(ctx context.Context, url string) ([]byte, int, time.Duration, error) {
	ctx, cancelar := context.WithTimeout(ctx, 3*time.Minute)
	defer cancelar()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("preparar petición: %w", err)
	}
	req.Header.Set("User-Agent", agente)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("conectar: %w", err)
	}
	defer resp.Body.Close()
	var espera time.Duration
	if s, errNum := strconv.Atoi(resp.Header.Get("Retry-After")); errNum == nil {
		espera = time.Duration(s) * time.Second
	}
	if enc := resp.Header.Get("Content-Encoding"); enc != "" && resp.StatusCode == http.StatusOK {
		return nil, 0, espera, fmt.Errorf("codificación no soportada %q", enc)
	}
	cuerpo, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, 0, espera, fmt.Errorf("leer respuesta: %w", err)
	}
	return cuerpo, resp.StatusCode, espera, nil
}

// elegirCapturas toma la salida del índice CDX ("marca estado" por línea) y
// devuelve las marcas utilizables, de la más reciente a la más antigua.
func elegirCapturas(salida string) []string {
	var marcas []string
	lineas := strings.Split(strings.TrimSpace(salida), "\n")
	for i := len(lineas) - 1; i >= 0 && len(marcas) < maxCandidato; i-- {
		campos := strings.Fields(lineas[i])
		if len(campos) == 2 && (campos[1] == "200" || campos[1] == "-") {
			marcas = append(marcas, campos[0])
		}
	}
	return marcas
}

// bajar pide la captura más cercana a la marca y, si no sirve, consulta el
// índice para probar otras capturas del mismo recurso.
func (c *cliente) bajar(ctx context.Context, marca, original string, valido func([]byte) bool) ([]byte, error) {
	cuerpo, err := c.pedir(ctx, c.archivo+"/web/"+marca+"id_/"+original)
	if err == nil && valido(cuerpo) {
		return cuerpo, nil
	}
	if err != nil && !errors.Is(err, errNoArchivado) {
		return nil, err
	}
	indice, err := c.pedir(ctx, c.archivo+"/cdx/search/cdx?fl=timestamp,statuscode&limit=-20&url="+original)
	if err != nil {
		return nil, err
	}
	for _, otra := range elegirCapturas(string(indice)) {
		cuerpo, err = c.pedir(ctx, c.archivo+"/web/"+otra+"id_/"+original)
		if err == nil && valido(cuerpo) {
			return cuerpo, nil
		}
		if err != nil && !errors.Is(err, errNoArchivado) {
			return nil, err
		}
	}
	return nil, errNoArchivado
}

var reDatos = regexp.MustCompile(`data-json="([^"]*)"`)

// leerHTML extrae los metadatos incrustados en la página archivada.
func leerHTML(pagina []byte) (metadatos, bool) {
	for _, m := range reDatos.FindAllSubmatch(pagina, -1) {
		var d struct {
			Inicial struct {
				Doc struct {
					Titulo  string       `json:"title"`
					Desc    string       `json:"description"`
					Fecha   string       `json:"originalPublishDateInISOString"`
					PubID   string       `json:"publicationId"`
					RevID   string       `json:"revisionId"`
					Paginas int          `json:"pageCount"`
					Tamanos []tamanoHoja `json:"fullPageImageDimensions"`
				} `json:"document"`
			} `json:"initialDocumentData"`
		}
		if json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &d) != nil {
			continue
		}
		x := d.Inicial.Doc
		if x.PubID == "" || x.RevID == "" || x.Paginas < 1 {
			continue
		}
		return metadatos{Titulo: x.Titulo, Descripcion: x.Desc, Fecha: x.Fecha, PubID: x.PubID,
			RevID: x.RevID, Paginas: x.Paginas, Tamanos: x.Tamanos, Origen: "pagina.html"}, true
	}
	return metadatos{}, false
}

// leerReader3 extrae los metadatos del archivo de diseño del lector.
func leerReader3(datos []byte) (metadatos, bool) {
	var d struct {
		Doc struct {
			Fecha   string       `json:"originalPublishDate"`
			PubID   string       `json:"publicationId"`
			RevID   string       `json:"revisionId"`
			Paginas []tamanoHoja `json:"pages"`
		} `json:"document"`
	}
	if json.Unmarshal(datos, &d) != nil || d.Doc.PubID == "" || d.Doc.RevID == "" || len(d.Doc.Paginas) == 0 {
		return metadatos{}, false
	}
	return metadatos{Fecha: d.Doc.Fecha, PubID: d.Doc.PubID, RevID: d.Doc.RevID,
		Paginas: len(d.Doc.Paginas), Tamanos: d.Doc.Paginas, Origen: "reader3.json"}, true
}

// nombreCarpeta evita nombres que ExFAT o Windows no aceptan.
func nombreCarpeta(slug string) string {
	limpio := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, slug)
	recortado := strings.TrimRight(limpio, ". ")
	if recortado != limpio {
		recortado += "_"
	}
	return recortado
}

func esJPEG(b []byte) bool {
	if len(b) < 128 || b[0] != 0xFF || b[1] != 0xD8 {
		return false
	}
	return bytes.Contains(b[len(b)-64:], []byte{0xFF, 0xD9})
}

func esBinario(b []byte) bool {
	t := bytes.TrimSpace(b)
	return len(t) > 0 && !bytes.HasPrefix(t, []byte("<!")) && !bytes.HasPrefix(t, []byte("<html"))
}

func existe(ruta string) bool {
	info, err := os.Stat(ruta)
	return err == nil && info.Size() > 0
}

// guardar escribe primero a un archivo temporal para no dejar piezas a medias.
func guardar(ruta string, datos []byte) error {
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return fmt.Errorf("crear carpeta: %w", err)
	}
	temporal := ruta + ".part"
	if err := os.WriteFile(temporal, datos, 0o644); err != nil {
		return fmt.Errorf("escribir %s: %w", temporal, err)
	}
	if err := os.Rename(temporal, ruta); err != nil {
		return fmt.Errorf("renombrar %s: %w", temporal, err)
	}
	return nil
}

func leerJSON(ruta string, destino any) bool {
	b, err := os.ReadFile(ruta)
	return err == nil && json.Unmarshal(b, destino) == nil
}

func guardarJSON(ruta string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("convertir a JSON: %w", err)
	}
	return guardar(ruta, b)
}

func (c *cliente) obtenerMetadatos(ctx context.Context, p publicacion, dir string) (metadatos, error) {
	var m metadatos
	if leerJSON(filepath.Join(dir, "datos.json"), &m) && m.PubID != "" {
		return m, nil
	}
	original := "https://issuu.com/iscsonora/docs/" + p.Slug
	pagina, err := c.bajar(ctx, p.MarcaTiempo, original, func(b []byte) bool { _, ok := leerHTML(b); return ok })
	ok := false
	switch {
	case err == nil:
		if m, ok = leerHTML(pagina); ok {
			if err := guardar(filepath.Join(dir, "pagina.html"), pagina); err != nil {
				return m, err
			}
		}
	case !errors.Is(err, errNoArchivado):
		return m, err
	}
	// El archivo del lector conserva rutas y tamaños; también sirve de respaldo.
	// Si la página ya dio los datos, este archivo es prescindible: pocos intentos.
	paraLector := *c
	if ok {
		paraLector.intentos = intentosAccesorio
	}
	lector, err := paraLector.bajar(ctx, p.MarcaTiempo, "https://reader3.isu.pub/iscsonora/"+p.Slug+"/reader3_4.json",
		func(b []byte) bool { _, ok := leerReader3(b); return ok })
	switch {
	case err == nil:
		if errG := guardar(filepath.Join(dir, "reader3.json"), lector); errG != nil {
			return m, errG
		}
		if !ok {
			m, ok = leerReader3(lector)
		}
	case errors.Is(err, errNoArchivado):
	case !ok || ctx.Err() != nil:
		return m, err
	default:
		log.Printf("  %s: se omite reader3.json (%v)", p.Slug, err)
	}
	if !ok {
		return m, errNoArchivado
	}
	m.Slug = p.Slug
	return m, guardarJSON(filepath.Join(dir, "datos.json"), m)
}

func (c *cliente) imagenes(ctx context.Context, p publicacion, m metadatos, dir string) ([]int, error) {
	faltan := []int{}
	for n := 1; n <= m.Paginas; n++ {
		destino := filepath.Join(dir, "paginas", fmt.Sprintf("pagina_%04d.jpg", n))
		if existe(destino) {
			continue
		}
		url := fmt.Sprintf("https://image.isu.pub/%s-%s/jpg/page_%d.jpg", m.RevID, m.PubID, n)
		datos, err := c.bajar(ctx, p.MarcaTiempo, url, esJPEG)
		if errors.Is(err, errNoArchivado) {
			faltan = append(faltan, n)
			continue
		}
		if err != nil {
			return faltan, err
		}
		if err := guardar(destino, datos); err != nil {
			return faltan, err
		}
	}
	return faltan, nil
}

func (c *cliente) capas(ctx context.Context, p publicacion, m metadatos, dir string) (faltan []int, sinTexto bool, err error) {
	faltan = []int{}
	base := fmt.Sprintf("https://layers.isu.pub/%s/%s/", m.PubID, m.RevID)
	una := func(url, destino string) (bool, error) {
		if existe(destino) {
			return true, nil
		}
		datos, err := c.bajar(ctx, p.MarcaTiempo, url, esBinario)
		if errors.Is(err, errNoArchivado) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return true, guardar(destino, datos)
	}
	hay, err := una(base+"text_v0/text_info.bin", filepath.Join(dir, "capas", "texto.bin"))
	if err != nil {
		return faltan, false, err
	}
	for n := 1; n <= m.Paginas; n++ {
		ok, err := una(fmt.Sprintf("%sv2/page_%d.bin", base, n), filepath.Join(dir, "capas", fmt.Sprintf("pagina_%04d.bin", n)))
		if err != nil {
			return faltan, !hay, err
		}
		if !ok {
			faltan = append(faltan, n)
		}
	}
	return faltan, !hay, nil
}

func leerInventario(ruta string) ([]publicacion, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil, fmt.Errorf("abrir inventario: %w", err)
	}
	filas, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")))).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("leer inventario: %w", err)
	}
	reMarca := regexp.MustCompile(`/web/(\d{14})/`)
	var lista []publicacion
	for i, f := range filas {
		if i == 0 || len(f) < 6 {
			continue
		}
		m := reMarca.FindStringSubmatch(f[5])
		if m == nil {
			return nil, fmt.Errorf("fila %d sin marca de tiempo", i+1)
		}
		lista = append(lista, publicacion{Slug: f[0], MarcaTiempo: m[1], URLArchivo: f[5]})
	}
	return lista, nil
}

// filtrar deja solo las publicaciones pedidas (lista separada por comas).
func filtrar(lista []publicacion, solo string) ([]publicacion, error) {
	if solo == "" {
		return lista, nil
	}
	pedidas := map[string]bool{}
	for _, s := range strings.Split(solo, ",") {
		pedidas[strings.TrimSpace(s)] = true
	}
	var salida []publicacion
	for _, p := range lista {
		if pedidas[p.Slug] {
			salida = append(salida, p)
			delete(pedidas, p.Slug)
		}
	}
	for s := range pedidas {
		return nil, fmt.Errorf("no está en el inventario: %q", s)
	}
	return salida, nil
}

func hayEspacio(ruta string) error {
	var s syscall.Statfs_t
	if err := syscall.Statfs(ruta, &s); err != nil {
		return fmt.Errorf("revisar el disco (¿está conectado?): %w", err)
	}
	if uint64(s.Bavail)*uint64(s.Bsize) < minLibre {
		return errors.New("quedan menos de 2 GB libres en el disco")
	}
	return nil
}

// procesar atiende una publicación en la fase indicada (1: páginas, 2: texto).
func (c *cliente) procesar(ctx context.Context, base string, p publicacion, fase int, reintentar bool) (estado, error) {
	dir := filepath.Join(base, "original", nombreCarpeta(p.Slug))
	rutaEstado := filepath.Join(dir, "estado.json")
	var e estado
	leerJSON(rutaEstado, &e)
	hecho := (fase == 1 && (e.Completa || e.MetadatosFaltantes || len(e.ImagenesFaltantes) > 0)) ||
		(fase == 2 && (e.CapasRevisadas || e.MetadatosFaltantes))
	if hecho && !(reintentar && (e.MetadatosFaltantes || len(e.ImagenesFaltantes) > 0 || len(e.CapasFaltantes) > 0)) {
		return e, nil
	}
	m, err := c.obtenerMetadatos(ctx, p, dir)
	switch {
	case errors.Is(err, errNoArchivado):
		e.MetadatosFaltantes = true
	case err != nil:
		return e, err
	case fase == 1:
		e.MetadatosFaltantes = false
		faltan, err := c.imagenes(ctx, p, m, dir)
		if err != nil {
			return e, err
		}
		e.ImagenesFaltantes, e.Completa = faltan, len(faltan) == 0
	default:
		faltan, sinTexto, err := c.capas(ctx, p, m, dir)
		if err != nil {
			return e, err
		}
		e.CapasFaltantes, e.SinTextoArchivado, e.CapasRevisadas = faltan, sinTexto, true
	}
	e.Actualizado = time.Now().Format(time.RFC3339)
	return e, guardarJSON(rutaEstado, e)
}

func ejecutar(ctx context.Context) error {
	base := flag.String("base", "", "carpeta del archivo en el disco externo")
	limite := flag.Int("limite", 0, "procesar solo las primeras N publicaciones (0 = todas)")
	pausa := flag.Duration("pausa", 700*time.Millisecond, "pausa entre peticiones")
	reintentar := flag.Bool("reintentar", false, "volver a pedir lo que quedó faltante")
	solo := flag.String("solo", "", "publicaciones concretas, separadas por comas")
	soloFase := flag.Int("fase", 0, "correr solo la fase 1 o 2 (0 = ambas)")
	flag.Parse()
	if *base == "" {
		return errors.New("falta -base")
	}
	lista, err := leerInventario(filepath.Join(*base, "inventario_publicaciones.csv"))
	if err != nil {
		return err
	}
	if lista, err = filtrar(lista, *solo); err != nil {
		return err
	}
	if *limite > 0 && *limite < len(lista) {
		lista = lista[:*limite]
	}
	if err := os.MkdirAll(filepath.Join(*base, "registro"), 0o755); err != nil {
		return fmt.Errorf("crear registro: %w", err)
	}
	bitacora, err := os.OpenFile(filepath.Join(*base, "registro", "descarga.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("abrir bitácora: %w", err)
	}
	defer bitacora.Close()
	log.SetOutput(io.MultiWriter(os.Stdout, bitacora))

	c := &cliente{http: &http.Client{}, archivo: "https://web.archive.org", pausa: *pausa, dormir: dormir}
	nombres := map[int]string{1: "imágenes de páginas", 2: "capas de texto"}
	for fase := 1; fase <= 2; fase++ {
		if *soloFase != 0 && fase != *soloFase {
			continue
		}
		log.Printf("=== Fase %d de 2: %s ===", fase, nombres[fase])
		errores, seguidos := 0, 0
		for i, p := range lista {
			if err := hayEspacio(*base); err != nil {
				return err
			}
			e, err := c.procesar(ctx, *base, p, fase, *reintentar)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				errores++
				seguidos++
				log.Printf("[%d/%d] %s: ERROR, queda pendiente: %v", i+1, len(lista), p.Slug, err)
				if seguidos >= 5 {
					return errors.New("5 publicaciones seguidas fallaron; vuelve a correr más tarde")
				}
				continue
			}
			seguidos = 0
			faltan := len(e.ImagenesFaltantes)
			if fase == 2 {
				faltan = len(e.CapasFaltantes)
			}
			switch {
			case e.MetadatosFaltantes:
				log.Printf("[%d/%d] %s: sin datos en el archivo", i+1, len(lista), p.Slug)
			case faltan > 0:
				log.Printf("[%d/%d] %s: faltan %d piezas", i+1, len(lista), p.Slug, faltan)
			default:
				log.Printf("[%d/%d] %s: completa", i+1, len(lista), p.Slug)
			}
		}
		log.Printf("Fin de la fase %d. Publicaciones pendientes por error: %d", fase, errores)
	}
	return nil
}

func main() {
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()
	if err := ejecutar(ctx); err != nil {
		log.Printf("detenido: %v (puedes volver a correr; continúa donde se quedó)", err)
		os.Exit(1)
	}
}
