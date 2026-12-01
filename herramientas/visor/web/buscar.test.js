const { test } = require('node:test');
const assert = require('node:assert/strict');
const { terminos, combinar, fragmento } = require('./buscar.js');

test('terminos ignora acentos, mayúsculas y palabras vacías', () => {
  for (const [entra, sale] of [
    ['  El NIÑO de Álamos  ', ['nino', 'alamos']],
    ['Ópera ópera', ['opera']],
    ['de la', []],
    ['México 2013', ['mexico', '2013']],
  ]) assert.deepEqual(terminos(entra), sale, entra);
});

test('combinar exige todas las palabras en la página o el título', () => {
  const a = new Map([[0, new Set([1, 2])], [1, new Set([0])], [2, new Set([4])]]);
  const b = new Map([[0, new Set([2, 3])], [1, new Set([0])], [3, new Set([1])]]);
  assert.deepEqual(combinar([a, b]), [
    { doc: 1, enTitulo: true, paginas: [] },
    { doc: 0, enTitulo: false, paginas: [2] },
  ]);
  assert.deepEqual(combinar([]), []);
});

test('fragmento resalta el texto original con acentos', () => {
  const f = fragmento('Concierto en\nÁlamos, Sonora', ['alamos'], 5);
  assert.equal(f.hallado, 'Álamos');
  assert.equal(f.antes, '…o en ');
  assert.equal(f.despues, ', Son…');
  assert.equal(fragmento('nada', ['xyz']), null);
});
