# EPCC Explore — Archivo ISC Sonora

Fecha: 2026-12-01, 11:19–11:52. Pregunta: ¿están todas las publicaciones?
Versión anterior de este informe: `EPCC_EXPLORE_2026-11-30.md`.

**Aviso:** durante la exploración otra herramienta o sesión cambió el visor (`etiquetas.go` nuevo; `main.go`, `visor_test.go`, `web/app.js` y `web/estilos.css` modificados a las 11:46–11:47; visor regenerado a las 11:50). No se identificó quién. No se editó código en esta exploración.

## 1. Base
Descargador y generador en Go sin módulos externos (OCR con Tesseract instalado); visor estático en HTML, CSS y JS que abre con `file://`. No es repositorio git.

## 2. Patrones
Originales en `original/<nombre>/` con `datos.json` y `estado.json`; `visor/` es derivado. Pruebas en `*_test.go` y `web/buscar.test.js`.

## 3. Línea base de hoy

### Cobertura
| Medida | Resultado |
|---|---|
| Publicaciones del inventario en disco y en el visor | 585 de 585 |
| Con todas sus páginas | 576 |
| Incompletas | 9 (3 parciales y 6 sin ninguna imagen) |
| Imágenes | 5,360 de 5,439 (faltan 79) |
| Imágenes con inicio o final de JPG inválido | 0 |
| Texto por página (conteo antes de la regeneración de las 11:50) | 2,834 original, 2,430 OCR, 175 sin texto |
| Publicaciones con texto ya revisado | 585 (6 sin `texto.bin`; 14 con capas por página faltantes) |

Fin de la descarga según el registro: 2026-12-01 02:29, 0 pendientes por error. No consta si se corrió `-reintentar` después.

Incompletas (páginas faltantes / total):
- `para_issuu-programa_udpd-2023_copy_2` 32/32
- `programa_udpd-2023` 16/16
- `postales_udpd_2023_copy-01` 14/14
- `fotos_p_carrusel_udpd2023-01` 12/12
- `convocatoria_dc_2023` 1/1
- `taller_de_escritura_creativa_postal_con_talleres_` 1/1
- `28_visual_blog_manuel_parra` 1/10 (pág. 3)
- `30de-enero-la-voz-de-alamos` 1/2 (pág. 1)
- `cartelera-mayo2013-web` 1/40 (pág. 1)

### Publicaciones fuera del inventario (hueco del inventario inicial)
Se hallaron como tarjetas «más de este autor» dentro de páginas guardadas. El inventario se hizo con las direcciones capturadas por Wayback y no las incluía. En Wayback se encontraron 1 o 2 registros de la miniatura de portada (`page_1_thumb_large.jpg`) y ninguna página completa; el servidor de imágenes respondió 403. Para la página y el lector, los índices respondieron vacíos, salvo dos consultas que no respondieron (503).

| Nombre | Título | Fecha en la tarjeta | Identificador |
|---|---|---|---|
| `programa_concierto_bses` | Programa concierto BSES 28 de marzo | 2023-03-28 | 230328162854-1447e619fc4d2b8a873ccac348d759a2 |
| `31_marzo_al_14_de_abril_2023_to_go_compressed` | Cartelera Cultural Semana Santa 2023 | 2023-04-01 | 230401052844-7bc684cd5a9a96d2aaa9da9874faa648 |
| `programa_general_muestra_estatal_beneficiarios_pec` | Muestra estatal beneficiarios PECDA Sonora 2022 | 2023-04-04 | 230404200328-81b4d419d493b6afd5b93e9874e7564d |
| `flyer-diainternacionaldelosmuseos-ig-1` | Programa Día Internacional de los Museos | 2023-05-09 | 230509005426-c94f8ef34d4284d64cdcf9307fd4685d |
| `diadelosmuseos-postal` | Día Internacional de los Museos | 2023-05-11 | 230511214254-764033bfb79d69b048e989d9eb71c340 |

`publicDocumentCount` en las páginas guardadas: 583 en 573 de ellas; también 584, 586, 590 y 591 (2). Es el conteo en el momento de cada captura y cambia con altas y bajas: **no se puede demostrar el total histórico**. Puede haber otras publicaciones sin ningún rastro.

### Cotejo independiente
- Índice de direcciones de la cuenta: 586 nombres; el único ajeno es `)`, basura.
- Índice `reader3`: 579 nombres, todos en el inventario.
- Búsqueda web (Tavily): 120 nombres enlazados; el único ajeno era un nombre cortado de `3_fanzine_udpd2017_issuu`. Los 3 hallados en sitios distintos de Issuu y archive.org están en el inventario (`festivalkino-programaissuu`, `programa_general_flh_web`, `programa_meb_2022_compressed`).
- Enlaces dentro de las 585 páginas guardadas: 590 nombres; los 5 ajenos son los de la tabla.
- Otras fuentes: `https://isc.sonora.gob.mx/media/attachments/2024/01/12/39faot_digital.pdf` responde (PDF, 3.2 MB); no se descargó ni se comprobó si corresponde a algo del archivo. Scribd (FAOT 2020), Publitas (FAOT 2023), dos páginas de padrekino.org y una nota de sonora.gob.mx no se pudieron extraer hoy. No se revisaron las publicaciones de Facebook una por una.

### Verificaciones (código vigente a las 11:50)
`gofmt` sin salida, `go vet` limpio. Go: descargar 8 pruebas, visor 12; pasan. `node --test`: 3 de 3. `node --check web/app.js`: bien. No hay linter configurado.

### Visor (Chrome sin ventana, `file://`, catálogo de las 11:50)
585 tarjetas, sin aviso de versión parcial, abre una imagen y no hubo errores de consola. Búsquedas: de 33 ms a 7.4 s (en una corrida anterior, hasta 15 s). No se midió la causa. No se revisaron la función nueva de etiquetas, otros anchos de pantalla ni las 12 leyes de UX sobre esta versión.

Servidor: no aplica (archivo local).

## 4. Reutilizable
Descargador reanudable (`-reintentar`, `-solo`), caché de OCR, e identificadores de la tabla para buscar copias.

## 5. Relevo
- **Rendimiento:** la búsqueda excede los 400 ms en varias consultas (`herramientas/visor/web/app.js`, función `buscarDocs`, cerca de la línea 92 antes de los cambios de hoy). Causa por medir.
- **Inventario:** decidir si se agregan las 5 como fichas «solo portada» (requiere cambiar descargador o generador).
- **Faltantes:** correr `-reintentar`; buscar las 5 y los programas UDPD 2023 en la computadora, el correo o el Drive de quienes los hicieron, o pedirlos al ISC o a Issuu.
- **Coordinación:** trabajar con una sola herramienta a la vez sobre `herramientas/`.
- **Pendientes del plan:** no hay `LEEME`, manifiesto SHA-256 ni `mis_articulos.csv` en la raíz; segunda copia sin comprobar.
- Los artículos propios de Roberto no se han identificado: falta el nombre con el que firmaba.
