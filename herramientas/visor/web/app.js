// Interfaz del archivo. Los textos vienen de terceros: siempre se insertan
// como texto (nunca como HTML).
(() => {
  const { plegar, terminos, combinar, fragmento } = window.Buscar;
  const datos = new Map();
  const cargas = new Map();
  const main = document.getElementById('contenido');
  let catalogo = null;
  let turno = 0; // evita que una carga lenta pise la pantalla nueva
  let teclas = null;
  let ultimaLista = '#/';

  window.ARCHIVO = {
    recibir: (tipo, clave, valor) => datos.set(`${tipo}:${clave}`, valor),
  };

  const cargar = (ruta, id) => {
    if (datos.has(id)) return Promise.resolve(datos.get(id));
    if (!cargas.has(id)) {
      cargas.set(id, new Promise((ok, mal) => {
        const s = document.createElement('script');
        s.src = ruta;
        s.onload = () => (datos.has(id) ? ok(datos.get(id)) : mal(new Error(`Archivo incompleto: ${ruta}`)));
        s.onerror = () => {
          cargas.delete(id);
          s.remove();
          mal(new Error(`No se pudo abrir ${ruta}. Revisa que el disco siga conectado.`));
        };
        document.head.append(s);
      }));
    }
    return cargas.get(id);
  };

  const el = (etiqueta, props = {}, ...hijos) => {
    const n = document.createElement(etiqueta);
    for (const [k, v] of Object.entries(props)) {
      if (k.startsWith('on')) n.addEventListener(k.slice(2), v);
      else if (k in n && typeof v !== 'string') n[k] = v;
      else if (v !== false && v != null) n.setAttribute(k, v);
    }
    n.append(...hijos.flat().filter((h) => h != null && h !== false));
    return n;
  };

  const ruta = (...partes) => partes.map(encodeURIComponent).join('/');
  const enlaceLeer = (p, n = 1) => `#/leer/${ruta(p.carpeta, String(n))}`;
  const BASE_IMAGENES = location.protocol === 'file:'
    ? 'original'
    : 'https://archive.org/download/archivo-isc-sonora/original';
  const rutaPagina = (p, n) => `${BASE_IMAGENES}/${ruta(p.carpeta)}/paginas/pagina_${String(n).padStart(4, '0')}.jpg`;
  const cuantas = (n, una, varias) => `${n} ${n === 1 ? una : varias}`;

  const fallo = (error) => {
    console.error(error);
    main.replaceChildren(el('div', { class: 'aviso', role: 'alert' },
      el('h1', {}, 'Algo no se pudo abrir'),
      el('p', {}, error.message),
      el('a', { class: 'boton', href: '#/' }, 'Volver al catálogo')));
  };

  const estadoDe = (p) => {
    if (!p.paginas) return 'No recuperada';
    if (p.faltan.length === p.paginas) return 'Sin imágenes';
    return p.faltan.length ? `Faltan ${cuantas(p.faltan.length, 'página', 'páginas')}` : '';
  };

  const tarjeta = (p, pagina = 1, extra = null) => el('li', { class: 'tarjeta' },
    el('a', { href: enlaceLeer(p, pagina) },
      el('span', { class: 'portada' }, p.portada
        ? el('img', { src: p.portada.split('/').map(encodeURIComponent).join('/'), alt: '', loading: 'lazy' })
        : el('span', {}, 'Sin portada')),
      el('span', { class: 'datos' },
        el('strong', {}, p.titulo),
        el('small', {}, [p.coleccion, p.anio, p.paginas ? cuantas(p.paginas, 'página', 'páginas') : '']
          .filter(Boolean).join(' · ')),
        estadoDe(p) && el('small', { class: 'etiqueta' }, estadoDe(p)),
        extra)));

  const selector = (etiqueta, nombre, todas, opciones, valor, alCambiar) => el('label', {}, etiqueta,
    el('select', { name: nombre, onchange: alCambiar },
      el('option', { value: '' }, todas),
      opciones.map(([v, t]) => el('option', { value: v, selected: v === valor }, t))));

  const direccionLista = (q, col, anio, etq) => {
    const params = new URLSearchParams();
    if (q) params.set('q', q);
    if (col) params.set('col', col);
    if (anio) params.set('anio', anio);
    if (etq) params.set('etq', etq);
    const texto = params.toString();
    return texto ? `#/?${texto}` : '#/';
  };

  const buscarDocs = async (palabras) => Promise.all(palabras.map(async (palabra) => {
    const encontrados = new Map();
    const clave = palabra.slice(0, 2);
    if (!catalogo.fragmentos.includes(clave)) return encontrados;
    const parte = await cargar(`visor/datos/indice/i_${clave}.js`, `indice:${clave}`);
    for (const [token, docs] of Object.entries(parte)) {
      if (!token.startsWith(palabra)) continue;
      for (const [doc, paginas] of Object.entries(docs)) {
        const actual = encontrados.get(Number(doc)) ?? new Set();
        paginas.forEach((n) => actual.add(n));
        encontrados.set(Number(doc), actual);
      }
    }
    return encontrados;
  }));

  const mostrarFragmento = async (p, pagina, palabras, destino) => {
    try {
      const hojas = await cargar(`visor/datos/publicaciones/${ruta(p.carpeta)}.js`, `publicacion:${p.carpeta}`);
      const f = fragmento(hojas[pagina - 1]?.texto ?? '', palabras);
      if (f) destino.append(' — ', f.antes, el('mark', {}, f.hallado), f.despues);
    } catch (error) {
      console.error(error);
      destino.append(' — no se pudo cargar el fragmento.');
    }
  };

  const pintarResultados = async (caja, q, col, anio, etq, mio) => {
    const etqPlegada = etq ? plegar(etq) : '';
    const entra = (p) => (!col || p.coleccion === col)
      && (!anio || p.anio === anio)
      && (!etqPlegada || (p.etiquetas ?? []).some((t) => plegar(t) === etqPlegada));
    if (!q) {
      const lista = catalogo.publicaciones.filter(entra)
        .sort((a, b) => b.anio.localeCompare(a.anio) || a.fecha.localeCompare(b.fecha));
      const anios = Map.groupBy
        ? Map.groupBy(lista, (p) => p.anio || 'Sin fecha')
        : lista.reduce((m, p) => m.set(p.anio || 'Sin fecha', [...(m.get(p.anio || 'Sin fecha') ?? []), p]), new Map());
      caja.replaceChildren(
        el('p', { class: 'cuenta', role: 'status' }, cuantas(lista.length, 'publicación', 'publicaciones')),
        ...[...anios].map(([a, ps]) => el('section', {}, el('h2', {}, a),
          el('ul', { class: 'rejilla' }, ps.map((p) => tarjeta(p))))),
        ...(lista.length ? [] : [el('p', { class: 'aviso' }, 'No hay publicaciones con esos filtros.')]));
      return;
    }
    const palabras = terminos(q);
    if (!palabras.length) {
      caja.replaceChildren(el('p', { class: 'aviso' }, 'Escribe una palabra o un nombre de al menos dos letras.'));
      return;
    }
    const espera = setTimeout(() => caja.replaceChildren(el('p', { class: 'aviso', role: 'status' }, 'Buscando…')), 300);
    try {
      const hallados = combinar(await buscarDocs(palabras))
        .map((r) => ({ ...r, p: catalogo.publicaciones[r.doc] }))
        .filter((r) => entra(r.p));
      if (mio !== turno) return;
      let visibles = 0;
      const lista = el('ul', { class: 'resultados' });
      const mas = el('button', { type: 'button', class: 'boton', onclick: () => agregar() }, 'Ver más resultados');
      const agregar = () => {
        for (const r of hallados.slice(visibles, visibles + 20)) {
          const primera = r.paginas[0] ?? 1;
          const resumen = el('span', { class: 'fragmento' }, r.paginas.length
            ? `Página ${primera}${r.paginas.length > 1 ? ` y ${r.paginas.length - 1} más` : ''}`
            : 'Coincide el título o la descripción');
          if (r.paginas.length) mostrarFragmento(r.p, primera, palabras, resumen);
          lista.append(tarjeta(r.p, primera, resumen));
        }
        visibles = Math.min(visibles + 20, hallados.length);
        mas.hidden = visibles >= hallados.length;
      };
      agregar();
      caja.replaceChildren(
        el('p', { class: 'cuenta', role: 'status' }, hallados.length
          ? cuantas(hallados.length, 'publicación encontrada', 'publicaciones encontradas')
          : `No encontré «${q}». Prueba con menos palabras, solo el apellido, o quita los filtros.`),
        lista, mas);
    } finally {
      clearTimeout(espera);
    }
  };

  const verCatalogo = async (params, mio) => {
    const q = (params.get('q') ?? '').trim();
    const col = params.get('col') ?? '';
    const anio = params.get('anio') ?? '';
    const etq = params.get('etq') ?? '';
    ultimaLista = direccionLista(q, col, anio, etq);
    document.title = q ? `«${q}» · Archivo ISC Sonora` : 'Archivo ISC Sonora';
    const anios = [...new Set(catalogo.publicaciones.map((p) => p.anio).filter(Boolean))].sort().reverse();
    const etiquetasOpc = (catalogo.etiquetas ?? []).map((e) => [e.nombre, `${e.nombre} (${e.total})`]);
    const campo = el('input', { type: 'search', name: 'q', id: 'q', value: q, placeholder: 'Palabra, nombre o evento', autocomplete: 'off' });
    const aplicar = (evento) => {
      evento?.preventDefault();
      const f = new FormData(formulario);
      location.hash = direccionLista(f.get('q').trim(), f.get('col'), f.get('anio'), f.get('etq') ?? '');
    };
    const formulario = el('form', { role: 'search', onsubmit: aplicar },
      el('div', { class: 'buscador' },
        el('label', { for: 'q', class: 'oculto' }, 'Buscar en el archivo'), campo,
        el('button', { type: 'submit', class: 'boton principal' }, 'Buscar')),
      el('div', { class: 'filtros' },
        selector('Colección', 'col', 'Todas', catalogo.colecciones
          .filter((c) => catalogo.publicaciones.some((p) => p.coleccion === c)).map((c) => [c, c]), col, aplicar),
        selector('Año', 'anio', 'Todos', anios.map((a) => [a, a]), anio, aplicar),
        etiquetasOpc.length > 0 && selector('Etiqueta', 'etq', 'Todas', etiquetasOpc, etq, aplicar),
        (q || col || anio || etq) && el('a', { class: 'boton', href: '#/' }, 'Quitar filtros')),
      (catalogo.etiquetas?.length > 0) && el('div', { class: 'chips', 'aria-label': 'Temas frecuentes' },
        catalogo.etiquetas.slice(0, 12).map((e) => el('a', {
          class: plegar(e.nombre) === plegar(etq) ? 'chip activo' : 'chip',
          href: direccionLista(q, col, anio, plegar(e.nombre) === plegar(etq) ? '' : e.nombre),
        }, e.nombre))));
    const caja = el('div', { id: 'resultados' });
    const parcial = catalogo.publicaciones.length < catalogo.totalInventario;
    main.className = 'catalogo';
    main.replaceChildren(
      el('header', {},
        el('div', { class: 'pleca-sonora', 'aria-hidden': 'true' }),
        el('div', { class: 'cabecera-marca' },
          el('img', { class: 'logo-isc', src: 'visor/img/logo-sonora.svg', alt: 'Gobierno de Sonora · Instituto Sonorense de Cultura' }),
          el('div', {},
            el('p', { class: 'insignia-isc' }, 'Instituto Sonorense de Cultura · Acervo Digital 2012–2023'),
            el('h1', {}, 'Archivo ISC Sonora'))),
        el('p', {}, `Publicaciones históricas de issuu.com/iscsonora recuperadas desde Wayback Machine por Roberto Eduardo Celis Robles · Fondo Thoth AC. Generado el ${catalogo.generado}.`),
        parcial && el('p', { class: 'etiqueta' },
          `Versión parcial: ${catalogo.publicaciones.length} de ${catalogo.totalInventario} publicaciones.`)),
      formulario, caja);
    await pintarResultados(caja, q, col, anio, etq, mio);
  };

  const verLector = async (carpeta, pedida, mio) => {
    const p = catalogo.publicaciones.find((x) => x.carpeta === carpeta);
    if (!p) throw new Error('Esa publicación no está en este archivo.');
    const hojas = await cargar(`visor/datos/publicaciones/${ruta(carpeta)}.js`, `publicacion:${carpeta}`);
    if (mio !== turno) return;
    document.title = `${p.titulo} · Archivo ISC Sonora`;
    let n = Math.min(Math.max(Number.parseInt(pedida, 10) || 1, 1), Math.max(p.paginas, 1));
    let zoom = 1;
    let panel = '';
    let direccion = 0;

    const escenario = el('div', { class: 'escenario', tabindex: '0', 'aria-label': 'Página de la publicación' });
    const lateral = el('aside', { class: 'panel', hidden: true });
    const contador = el('span', { role: 'status' });
    const barra = el('progress', { max: Math.max(p.paginas, 1), 'aria-label': 'Avance de lectura' });
    const anterior = el('button', { type: 'button', class: 'boton', onclick: () => ir(n - 1) }, '← Anterior');
    const siguiente = el('button', { type: 'button', class: 'boton principal', onclick: () => ir(n + 1) }, 'Siguiente →');
    const fin = el('div', { class: 'fin', hidden: true });
    const menos = el('button', { type: 'button', class: 'boton', 'aria-label': 'Alejar', onclick: () => acercar(-0.5) }, '−');
    const nivelZoom = el('span', { class: 'nivel-zoom', 'aria-live': 'polite' }, '100%');
    const mas = el('button', { type: 'button', class: 'boton', 'aria-label': 'Acercar', onclick: () => acercar(0.5) }, '+');
    const ajustar = el('button', { type: 'button', class: 'boton', onclick: () => fijarZoom(1) }, 'Ajustar');
    const botones = {};

    const precargar = (num) => {
      if (num < 1 || num > p.paginas || p.faltan.includes(num)) return;
      const pre = new Image();
      pre.src = rutaPagina(p, num);
    };

    const pintarPagina = (focoRelativo = null) => {
      if (!p.paginas || p.faltan.includes(n)) {
        escenario.classList.remove('ampliado');
        escenario.replaceChildren(el('p', { class: 'aviso' }, p.paginas
          ? `La página ${n} no se conservó en el archivo.`
          : 'Esta publicación no se pudo recuperar. En «Ficha» están los enlaces para buscarla.'));
        return;
      }
      const lenta = setTimeout(() => escenario.classList.add('cargando'), 300);
      const quitar = () => { clearTimeout(lenta); escenario.classList.remove('cargando'); };
      const claseAnim = direccion > 0 ? 'pagina-sig' : (direccion < 0 ? 'pagina-ant' : '');
      direccion = 0;
      const img = el('img', {
        src: rutaPagina(p, n),
        class: claseAnim,
        alt: `Página ${n} de ${p.titulo}. El texto está en el botón Texto.`,
        draggable: 'false',
        onload: () => {
          quitar();
          if (focoRelativo && zoom > 1) {
            escenario.scrollLeft = Math.max(0, img.offsetWidth * focoRelativo.x - escenario.clientWidth / 2);
            escenario.scrollTop = Math.max(0, img.offsetHeight * focoRelativo.y - escenario.clientHeight / 2);
          }
          precargar(n + 1);
          precargar(n - 1);
        },
        onerror: () => {
          quitar();
          escenario.replaceChildren(el('p', { class: 'aviso', role: 'alert' },
            location.protocol === 'file:'
              ? 'No se pudo abrir la imagen. ¿Sigue conectado el disco?'
              : 'Esta página aún está en proceso de subida a Internet Archive o no se conservó.'));
        },
      });
      img.addEventListener('dblclick', (e) => {
        const rect = img.getBoundingClientRect();
        const fx = rect.width ? (e.clientX - rect.left) / rect.width : 0.5;
        const fy = rect.height ? (e.clientY - rect.top) / rect.height : 0.5;
        fijarZoom(zoom > 1 ? 1 : 2, { x: fx, y: fy });
      });
      escenario.classList.toggle('ampliado', zoom > 1);
      if (zoom > 1) img.style.width = `${zoom * 100}%`;
      escenario.replaceChildren(img);
      if (!focoRelativo) escenario.scrollTo(0, 0);
    };

    const copiar = async (texto, estado) => {
      try {
        await navigator.clipboard.writeText(texto);
        estado.textContent = 'Texto copiado.';
      } catch (error) {
        console.error(error);
        estado.textContent = 'El navegador no dejó copiar. Selecciona el texto y cópialo a mano.';
      }
    };

    const dato = (nombre, valor) => valor ? [el('dt', {}, nombre), el('dd', {}, valor)] : [];
    const externo = (url) => el('a', { href: url, target: '_blank', rel: 'noopener noreferrer' }, url);

    const pintarPanel = () => {
      lateral.hidden = !panel;
      for (const [k, b] of Object.entries(botones)) b.setAttribute('aria-expanded', String(k === panel));
      if (!panel) return;
      const cuerpo = [];
      if (panel === 'Páginas') {
        cuerpo.push(el('ol', { class: 'miniaturas' }, Array.from({ length: p.paginas }, (_, i) => el('li', {},
          el('button', { type: 'button', 'aria-current': i + 1 === n ? 'page' : false, onclick: () => ir(i + 1) },
            p.faltan.includes(i + 1) ? el('span', {}, 'Falta') : el('img', { src: rutaPagina(p, i + 1), alt: '', loading: 'lazy' }),
            el('small', {}, String(i + 1)))))));
      } else if (panel === 'Texto') {
        const hoja = hojas[n - 1];
        if (!hoja?.texto) cuerpo.push(el('p', {}, 'No hay texto disponible para esta página.'));
        else {
          const estado = el('p', { role: 'status' });
          cuerpo.push(
            el('p', { class: 'etiqueta' }, hoja.origen === 'ocr'
              ? 'Texto reconocido automáticamente (OCR): puede tener errores.'
              : 'Texto original conservado de Issuu; el orden puede no ser el de lectura.'),
            el('button', { type: 'button', class: 'boton', onclick: () => copiar(hoja.texto, estado) }, 'Copiar texto'),
            estado, el('pre', {}, hoja.texto));
        }
      } else {
        const rels = (p.relacionadas ?? [])
          .map((c) => catalogo.publicaciones.find((x) => x.carpeta === c))
          .filter(Boolean);
        cuerpo.push(el('dl', {},
          ...dato('Título', p.titulo), ...dato('Descripción', p.descripcion),
          ...dato('Publicada en Issuu', p.fecha.slice(0, 10)), ...dato('Colección', p.coleccion),
          ...(p.etiquetas?.length ? [el('dt', {}, 'Etiquetas'), el('dd', {},
            el('div', { class: 'chips' }, p.etiquetas.map((t) =>
              el('a', { class: 'chip', href: direccionLista('', '', '', t) }, t))))] : []),
          ...dato('Páginas', p.paginas ? String(p.paginas) : ''),
          ...dato('Páginas faltantes', p.faltan.join(', ')),
          ...dato('Nombre en Issuu', p.slug),
          ...dato('Identificador', p.publicationId), ...dato('Revisión', p.revisionId),
          ...dato('Enlace permanente (dossier / SEO)', el('a', { href: `visor/fichas/${ruta(p.carpeta)}.html`, target: '_blank', rel: 'noopener noreferrer' }, `visor/fichas/${p.carpeta}.html`)),
          ...dato('Dirección original (necesita internet)', externo(p.issuu)),
          ...dato('Copia en Wayback (necesita internet)', externo(p.wayback))));
        if (rels.length) {
          cuerpo.push(el('h3', { class: 'subtitulo-panel' }, 'Publicaciones relacionadas'),
            el('ul', { class: 'relacionadas' }, rels.map((r) => el('li', {},
              el('a', { href: enlaceLeer(r) }, r.titulo),
              el('small', {}, [r.coleccion, r.anio].filter(Boolean).join(' · '))))));
        }
      }
      lateral.replaceChildren(
        el('div', { class: 'panel-titulo' }, el('h2', {}, panel),
          el('button', { type: 'button', class: 'boton', onclick: () => alternar(panel) }, 'Cerrar')),
        ...cuerpo);
    };

    const alternar = (nombre) => { panel = panel === nombre ? '' : nombre; pintarPanel(); };

    const pintarFin = () => {
      const ultima = p.paginas > 0 && n >= p.paginas;
      fin.hidden = !ultima;
      if (!ultima) return;
      const hermanas = catalogo.publicaciones.filter((x) => x.coleccion === p.coleccion)
        .sort((a, b) => a.fecha.localeCompare(b.fecha));
      const otra = hermanas[hermanas.indexOf(p) + 1];
      const rels = (p.relacionadas ?? [])
        .map((c) => catalogo.publicaciones.find((x) => x.carpeta === c))
        .filter((x) => x && x.carpeta !== otra?.carpeta)
        .slice(0, 2);
      fin.replaceChildren(el('span', {}, 'Fin de la publicación.'),
        el('a', { class: 'boton', href: ultimaLista }, 'Volver al catálogo'),
        ...(otra ? [el('a', { class: 'boton', href: enlaceLeer(otra) }, `Siguiente de ${p.coleccion} →`)] : []),
        ...rels.map((r) => el('a', { class: 'boton', href: enlaceLeer(r) }, `Relacionada: ${r.titulo}`)));
    };

    const actualizar = (focoRelativo = null) => {
      contador.textContent = p.paginas ? `Página ${n} de ${p.paginas}` : 'Sin páginas';
      barra.value = p.paginas ? n : 0;
      anterior.disabled = n <= 1;
      siguiente.disabled = n >= p.paginas;
      menos.disabled = zoom <= 1;
      mas.disabled = zoom >= 4;
      ajustar.disabled = zoom === 1;
      nivelZoom.textContent = `${Math.round(zoom * 100)}%`;
      pintarPagina(focoRelativo);
      pintarPanel();
      pintarFin();
    };

    const ir = (destino) => {
      if (destino < 1 || destino > p.paginas || destino === n) return;
      direccion = destino > n ? 1 : -1;
      n = destino;
      // Cambia la dirección sin volver a construir el lector.
      history.replaceState(null, '', enlaceLeer(p, n));
      actualizar();
    };

    const fijarZoom = (nuevoZoom, focoRelativo = null) => {
      zoom = Math.min(4, Math.max(1, nuevoZoom));
      actualizar(focoRelativo);
    };

    const acercar = (paso) => fijarZoom(zoom + paso);

    let arrastre = null;
    escenario.addEventListener('pointerdown', (e) => {
      if (zoom <= 1 || e.button !== 0 || e.pointerType === 'touch') return;
      arrastre = { x: e.clientX, y: e.clientY, sx: escenario.scrollLeft, sy: escenario.scrollTop };
      escenario.classList.add('arrastrando');
      escenario.setPointerCapture?.(e.pointerId);
    });
    escenario.addEventListener('pointermove', (e) => {
      if (!arrastre) return;
      escenario.scrollLeft = arrastre.sx - (e.clientX - arrastre.x);
      escenario.scrollTop = arrastre.sy - (e.clientY - arrastre.y);
    });
    const soltarArrastre = () => {
      if (!arrastre) return;
      arrastre = null;
      escenario.classList.remove('arrastrando');
    };
    escenario.addEventListener('pointerup', soltarArrastre);
    escenario.addEventListener('pointercancel', soltarArrastre);

    escenario.addEventListener('wheel', (e) => {
      if (!(e.ctrlKey || e.metaKey)) return;
      e.preventDefault();
      acercar(e.deltaY < 0 ? 0.5 : -0.5);
    }, { passive: false });

    let toque = null;
    escenario.addEventListener('touchstart', (e) => {
      toque = zoom === 1 && e.touches.length === 1 ? [e.touches[0].clientX, e.touches[0].clientY] : null;
    }, { passive: true });
    escenario.addEventListener('touchend', (e) => {
      if (!toque) return;
      const dx = e.changedTouches[0].clientX - toque[0];
      const dy = e.changedTouches[0].clientY - toque[1];
      if (Math.abs(dx) > 60 && Math.abs(dx) > Math.abs(dy) * 1.5) ir(n + (dx < 0 ? 1 : -1));
      toque = null;
    }, { passive: true });

    teclas = (e) => {
      if (e.target.closest?.('input, select, textarea') || e.metaKey || e.ctrlKey || e.altKey) return;
      if (e.key === 'Escape' && panel) alternar(panel);
      else if (zoom === 1 && e.key === 'ArrowRight') ir(n + 1);
      else if (zoom === 1 && e.key === 'ArrowLeft') ir(n - 1);
    };

    for (const nombre of ['Páginas', 'Texto', 'Ficha']) {
      botones[nombre] = el('button', { type: 'button', class: 'boton', onclick: () => alternar(nombre) }, nombre);
    }
    main.className = 'lector';
    main.replaceChildren(
      el('header', {}, el('a', { class: 'boton', href: ultimaLista }, '← Catálogo'), el('h1', {}, p.titulo)),
      el('div', { class: 'herramientas' }, ...Object.values(botones),
        el('span', { class: 'zoom' }, menos, nivelZoom, mas, ajustar)),
      el('div', { class: 'cuerpo' }, escenario, lateral),
      fin,
      el('nav', { class: 'paso', 'aria-label': 'Páginas' }, anterior, el('div', {}, contador, barra), siguiente));
    actualizar();
  };

  const navegar = async () => {
    turno += 1;
    const mio = turno;
    teclas = null;
    const [camino, consulta = ''] = location.hash.slice(1).split('?');
    try {
      const partes = camino.split('/').filter(Boolean).map(decodeURIComponent);
      if (partes[0] === 'leer') await verLector(partes[1], partes[2], mio);
      else if (camino !== 'contenido') await verCatalogo(new URLSearchParams(consulta), mio);
      window.scrollTo(0, 0);
    } catch (error) {
      if (mio === turno) fallo(error);
    }
  };

  const iniciar = async () => {
    try {
      catalogo = await cargar('visor/datos/catalogo.js', 'catalogo:');
      document.addEventListener('keydown', (e) => teclas?.(e));
      window.addEventListener('hashchange', navegar);
      await navegar();
    } catch (error) {
      fallo(error);
    }
  };

  iniciar();
})();
