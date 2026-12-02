package main

import (
	"bytes"
	"fmt"
	"html/template"
	"net/url"
	"path/filepath"
	"strings"
)

const urlSitioBase = "https://fondothothac.github.io/archivo-isc-sonora/"

type fichaPagina struct {
	Numero int
	Texto  string
	Origen string
}

type fichaRel struct {
	Carpeta   string
	Titulo    string
	Coleccion string
	Anio      string
}

type datosFichaHTML struct {
	Ficha       ficha
	URLPropia   string
	URLPortada  string
	URLLector   string
	URLArchive  string
	Descripcion string
	Keywords    string
	Paginas     []fichaPagina
	Relacionado []fichaRel
}

var plantillaFicha = template.Must(template.New("ficha").Parse(`<!doctype html>
<html lang="es">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.Ficha.Titulo}} · Archivo ISC Sonora</title>
  <meta name="description" content="{{.Descripcion}}">
  {{- if .Keywords}}
  <meta name="keywords" content="{{.Keywords}}">
  {{- end}}
  <meta name="author" content="Instituto Sonorense de Cultura · Archivo por Roberto Eduardo Celis Robles · Fondo Thoth AC">
  <meta name="robots" content="index, follow, max-image-preview:large">
  <link rel="canonical" href="{{.URLPropia}}">
  <meta property="og:type" content="article">
  <meta property="og:locale" content="es_MX">
  <meta property="og:site_name" content="Archivo ISC Sonora · Fondo Thoth AC">
  <meta property="og:title" content="{{.Ficha.Titulo}}">
  <meta property="og:description" content="{{.Descripcion}}">
  <meta property="og:url" content="{{.URLPropia}}">
  {{- if .URLPortada}}
  <meta property="og:image" content="{{.URLPortada}}">
  {{- end}}
  <meta name="twitter:card" content="summary_large_image">
  <meta name="twitter:title" content="{{.Ficha.Titulo}}">
  <meta name="twitter:description" content="{{.Descripcion}}">
  <link rel="stylesheet" href="../estilos.css">
</head>
<body>
  <main class="catalogo">
    <header>
      <div class="pleca-sonora" aria-hidden="true"></div>
      <div class="cabecera-marca">
        <img class="logo-isc" src="../img/logo-sonora.svg" alt="Gobierno de Sonora · Instituto Sonorense de Cultura">
        <div>
          <p class="insignia-isc">{{.Ficha.Coleccion}}{{if .Ficha.Anio}} · {{.Ficha.Anio}}{{end}} · Archivo ISC Sonora</p>
          <h1>{{.Ficha.Titulo}}</h1>
        </div>
      </div>
      {{- if .Ficha.Descripcion}}
      <p>{{.Ficha.Descripcion}}</p>
      {{- end}}
      <p class="chips">
        <a class="boton principal" href="{{.URLLector}}">Abrir en el lector ({{.Ficha.Paginas}} páginas)</a>
        <a class="boton" href="../../index.html">← Volver al catálogo</a>
      </p>
    </header>

    <section aria-label="Ficha bibliográfica">
      <h2>Ficha de referencia (dossier)</h2>
      <dl class="panel" style="width:auto;border:1px solid var(--borde);border-radius:var(--radio);padding:16px;">
        {{- if .Ficha.Fecha}}
        <dt>Fecha de publicación en Issuu</dt><dd>{{slice .Ficha.Fecha 0 10}}</dd>
        {{- end}}
        <dt>Colección</dt><dd>{{.Ficha.Coleccion}}</dd>
        <dt>Páginas</dt><dd>{{.Ficha.Paginas}}</dd>
        {{- if .Ficha.Etiquetas}}
        <dt>Etiquetas</dt>
        <dd class="chips">
          {{- range .Ficha.Etiquetas}}
          <a class="chip" href="../../index.html#/?etq={{urlquery .}}">{{.}}</a>
          {{- end}}
        </dd>
        {{- end}}
        {{- if .Ficha.Wayback}}
        <dt>Respaldo en Wayback Machine</dt><dd><a href="{{.Ficha.Wayback}}" rel="noopener noreferrer">{{.Ficha.Wayback}}</a></dd>
        {{- end}}
        <dt>Respaldo en Internet Archive</dt><dd><a href="{{.URLArchive}}" rel="noopener noreferrer">{{.URLArchive}}</a></dd>
      </dl>
    </section>

    {{- if .Relacionado}}
    <section aria-label="Publicaciones relacionadas">
      <h2>Publicaciones relacionadas</h2>
      <ul class="relacionadas">
        {{- range .Relacionado}}
        <li>
          <a href="{{urlquery .Carpeta}}.html">{{.Titulo}}</a>
          <small>{{.Coleccion}}{{if .Anio}} · {{.Anio}}{{end}}</small>
        </li>
        {{- end}}
      </ul>
    </section>
    {{- end}}

    {{- if .Paginas}}
    <section aria-label="Contenido textual">
      <h2>Texto indexado de la publicación</h2>
      {{- range .Paginas}}
      <article id="p{{.Numero}}" style="background:var(--superficie);border:1px solid var(--borde);border-radius:var(--radio);padding:14px 16px;margin-bottom:12px;">
        <h3 style="margin:0 0 8px;font-size:15px;color:var(--acento);">Página {{.Numero}}</h3>
        <pre style="white-space:pre-wrap;overflow-wrap:anywhere;font:inherit;margin:0;">{{.Texto}}</pre>
      </article>
      {{- end}}
    </section>
    {{- end}}
  </main>
</body>
</html>
`))

func resumirDescripcion(f ficha, hojas []hoja) string {
	base := strings.TrimSpace(f.Descripcion)
	if base == "" {
		for _, h := range hojas {
			t := strings.TrimSpace(strings.Join(strings.Fields(h.Texto), " "))
			if len(t) > 20 {
				base = t
				break
			}
		}
	}
	if base == "" {
		base = fmt.Sprintf("Publicación del Instituto Sonorense de Cultura (%s, %s).", f.Coleccion, f.Anio)
	}
	r := []rune(base)
	if len(r) > 220 {
		base = string(r[:217]) + "…"
	}
	return base
}

func escribirFichasYSitemap(base, nuevoVisor string, fichas []ficha, hojasPorDoc [][]hoja, fechaGen string) error {
	porCarpeta := make(map[string]ficha, len(fichas))
	for _, f := range fichas {
		porCarpeta[f.Carpeta] = f
	}

	var urlsSitemap []string
	urlsSitemap = append(urlsSitemap, urlSitioBase)

	for i, f := range fichas {
		escCarpeta := url.PathEscape(f.Carpeta)
		urlPropia := urlSitioBase + "visor/fichas/" + escCarpeta + ".html"
		urlsSitemap = append(urlsSitemap, urlPropia)

		var paginas []fichaPagina
		for _, h := range hojasPorDoc[i] {
			if strings.TrimSpace(h.Texto) != "" {
				paginas = append(paginas, fichaPagina{Numero: h.N, Texto: h.Texto, Origen: h.Origen})
			}
		}
		var rels []fichaRel
		for _, rc := range f.Relacionadas {
			if rf, ok := porCarpeta[rc]; ok {
				rels = append(rels, fichaRel{Carpeta: rf.Carpeta, Titulo: rf.Titulo, Coleccion: rf.Coleccion, Anio: rf.Anio})
			}
		}

		portada := ""
		if f.Portada != "" {
			portada = urlSitioBase + "visor/miniaturas/" + escCarpeta + ".jpg"
		}
		datos := datosFichaHTML{
			Ficha:       f,
			URLPropia:   urlPropia,
			URLPortada:  portada,
			URLLector:   "../../index.html#/leer/" + escCarpeta + "/1",
			URLArchive:  "https://archive.org/details/archivo-isc-sonora",
			Descripcion: resumirDescripcion(f, hojasPorDoc[i]),
			Keywords:    strings.Join(append([]string{"ISC Sonora", f.Coleccion, f.Anio}, f.Etiquetas...), ", "),
			Paginas:     paginas,
			Relacionado: rels,
		}
		var buf bytes.Buffer
		if err := plantillaFicha.Execute(&buf, datos); err != nil {
			return fmt.Errorf("renderizar ficha %s: %w", f.Carpeta, err)
		}
		if err := escribir(filepath.Join(nuevoVisor, "fichas", f.Carpeta+".html"), buf.Bytes()); err != nil {
			return err
		}
	}

	var sm bytes.Buffer
	sm.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sm.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for idx, u := range urlsSitemap {
		prio := "0.8"
		if idx == 0 {
			prio = "1.0"
		}
		sm.WriteString(fmt.Sprintf("  <url><loc>%s</loc><lastmod>%s</lastmod><priority>%s</priority></url>\n",
			template.HTMLEscapeString(u), fechaGen, prio))
	}
	sm.WriteString("</urlset>\n")
	return escribir(filepath.Join(base, "sitemap.xml"), sm.Bytes())
}
