#!/usr/bin/env python3
"""Sube las páginas JPG de original/ a Internet Archive de forma reanudable."""
import glob
import os
import sys
import time
import truststore

truststore.inject_into_ssl()

import internetarchive as ia

BASE = "/Volumes/Programas/Archivo_ISC_Issuu"
ITEM = "archivo-isc-sonora"
LOG_PATH = os.path.join(BASE, "registro", "subida_ia.log")

METADATA = {
    "mediatype": "texts",
    "title": "Archivo ISC Sonora (Issuu 2012-2023)",
    "creator": "Instituto Sonorense de Cultura",
    "contributor": "Fondo Thoth AC",
    "language": "spa",
    "description": (
        "Publicaciones históricas del Instituto Sonorense de Cultura "
        "(issuu.com/iscsonora, 2012-2023) recuperadas desde Wayback Machine "
        "y preservadas por Fondo Thoth AC."
    ),
}


def log(msg: str) -> None:
    linea = f"{time.strftime('%Y/%m/%d %H:%M:%S')} {msg}"
    print(linea, flush=True)
    os.makedirs(os.path.dirname(LOG_PATH), exist_ok=True)
    with open(LOG_PATH, "a", encoding="utf-8") as f:
        f.write(linea + "\n")


def main() -> int:
    os.chdir(BASE)
    patron = os.path.join("original", "*", "paginas", "*.jpg")
    locales = sorted(
        p for p in glob.glob(patron)
        if not os.path.basename(p).startswith("._")
    )
    log(f"Imágenes locales encontradas: {len(locales)}")

    item = ia.get_item(ITEM)
    existentes = {f["name"] for f in item.files} if item.exists else set()
    pendientes = [p for p in locales if p not in existentes]
    log(f"Ya en archive.org: {len(existentes)} | Pendientes: {len(pendientes)}")

    if not pendientes:
        log("Nada pendiente. Subida completa.")
        return 0

    lote_tam = 20
    meta = METADATA if not item.exists else {}
    total = len(pendientes)
    for idx in range(0, total, lote_tam):
        lote = pendientes[idx : idx + lote_tam]
        files_map = {p: p for p in lote}
        for intento in range(1, 6):
            try:
                resp = ia.upload(
                    ITEM,
                    files=files_map,
                    metadata=meta if idx == 0 else {},
                    queue_derive=False,
                    checksum=True,
                    retries=5,
                    retries_sleep=15,
                    verbose=False,
                )
                ok = all(r.status_code in (200, 201) for r in resp)
                if ok:
                    log(f"[{min(idx + len(lote), total)}/{total}] subidas {len(lote)} páginas (última: {lote[-1]})")
                    meta = {}
                    break
                raise RuntimeError(f"HTTP {[r.status_code for r in resp]}")
            except Exception as e:
                log(f"  aviso intento {intento}/5 en lote {idx}: {e}")
                if intento == 5:
                    log("Detenido por errores repetidos; vuelve a correr para reanudar.")
                    return 1
                time.sleep(20 * intento)

    log("Subida a archive.org completada.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
