// Funciones de búsqueda sin dependencias del navegador (se prueban con Node).
// Sin módulos ES: con file:// el navegador no los carga.
(() => {
  // Debe coincidir con el mapa "vacias" de indice.go.
  const VACIAS = new Set(['al', 'con', 'de', 'del', 'el', 'en', 'es', 'la', 'las', 'lo', 'los',
    'por', 'que', 'se', 'su', 'un', 'una', 'para']);

  const plegar = (s) => s.toLowerCase().normalize('NFD').replace(/\p{Mn}/gu, '')
    .replaceAll('ﬁ', 'fi').replaceAll('ﬂ', 'fl');

  const terminos = (s) => [...new Set(plegar(s).split(/[^a-z0-9]+/)
    .filter((p) => p.length >= 2 && p.length <= 30 && !VACIAS.has(p)))];

  // porTermino: por cada palabra buscada, un Map documento -> Set de páginas
  // (la página 0 es el título). Una página coincide si cada palabra está en
  // ella o en el título, y al menos una está en la página.
  const combinar = (porTermino) => {
    if (!porTermino.length) return [];
    const salida = [];
    for (const doc of porTermino[0].keys()) {
      if (!porTermino.every((m) => m.has(doc))) continue;
      const sets = porTermino.map((m) => m.get(doc));
      const enTitulo = sets.every((s) => s.has(0));
      const candidatas = new Set(sets.flatMap((s) => [...s]).filter((p) => p > 0));
      const paginas = [...candidatas]
        .filter((p) => sets.every((s) => s.has(p) || s.has(0)))
        .sort((a, b) => a - b);
      if (enTitulo || paginas.length) salida.push({ doc, enTitulo, paginas });
    }
    return salida.sort((a, b) => b.enTitulo - a.enTitulo
      || b.paginas.length - a.paginas.length || a.doc - b.doc);
  };

  // Pliega letra por letra conservando posiciones, para recortar el original.
  const plegarAlineado = (s) => Array.from(s, (c) => {
    const p = plegar(c);
    return p.length === 1 && c.length === 1 ? p : c;
  }).join('');

  const fragmento = (texto, palabras, radio = 70) => {
    const original = texto.normalize('NFC').replace(/\s+/g, ' ');
    const plano = plegarAlineado(original);
    let inicio = -1;
    let largo = 0;
    for (const p of palabras) {
      const i = plano.indexOf(p);
      if (i >= 0 && (inicio < 0 || i < inicio)) [inicio, largo] = [i, p.length];
    }
    if (inicio < 0) return null;
    const desde = Math.max(0, inicio - radio);
    const hasta = Math.min(original.length, inicio + largo + radio);
    return {
      antes: (desde > 0 ? '…' : '') + original.slice(desde, inicio),
      hallado: original.slice(inicio, inicio + largo),
      despues: original.slice(inicio + largo, hasta) + (hasta < original.length ? '…' : ''),
    };
  };

  const api = { plegar, terminos, combinar, fragmento };
  if (typeof module !== 'undefined') module.exports = api;
  else window.Buscar = api;
})();
