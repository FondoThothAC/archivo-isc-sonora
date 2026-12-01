package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// El texto de Issuu viene en Protocol Buffers sin esquema publicado. De lo
// observado: raíz campo 1 = página; en la página, 1 = número y 4 = renglón;
// en el renglón, 1 = texto.

var errDanado = errors.New("capa de texto dañada")

type campo struct {
	numero, tipo int
	valor        uint64
	datos        []byte
}

func leerCampos(b []byte) ([]campo, error) {
	var salida []campo
	for len(b) > 0 {
		clave, n := binary.Uvarint(b)
		if n <= 0 || clave>>3 == 0 {
			return nil, errDanado
		}
		b = b[n:]
		c := campo{numero: int(clave >> 3), tipo: int(clave & 7)}
		largo := 0
		switch c.tipo {
		case 0:
			v, m := binary.Uvarint(b)
			if m <= 0 {
				return nil, errDanado
			}
			c.valor, largo = v, m
		case 1:
			largo = 8
		case 5:
			largo = 4
		case 2:
			v, m := binary.Uvarint(b)
			if m <= 0 || v > uint64(len(b)-m) {
				return nil, errDanado
			}
			b = b[m:]
			largo = int(v)
		default:
			return nil, errDanado
		}
		if largo > len(b) {
			return nil, errDanado
		}
		c.datos, b = b[:largo], b[largo:]
		salida = append(salida, c)
	}
	return salida, nil
}

func limpiar(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "")))
}

// decodificarTexto devuelve el texto de cada página, un renglón por línea.
func decodificarTexto(b []byte) (map[int]string, error) {
	raiz, err := leerCampos(b)
	if err != nil {
		return nil, fmt.Errorf("leer raíz: %w", err)
	}
	paginas := map[int]string{}
	for _, p := range raiz {
		if p.numero != 1 || p.tipo != 2 {
			continue
		}
		dentro, err := leerCampos(p.datos)
		if err != nil {
			return nil, fmt.Errorf("leer página: %w", err)
		}
		numero := 0
		var renglones []string
		for _, c := range dentro {
			switch {
			case c.numero == 1 && c.tipo == 0:
				numero = int(c.valor)
			case c.numero == 4 && c.tipo == 2:
				renglon, err := leerCampos(c.datos)
				if err != nil {
					return nil, fmt.Errorf("leer renglón: %w", err)
				}
				for _, r := range renglon {
					if r.numero == 1 && r.tipo == 2 {
						if t := limpiar(string(r.datos)); t != "" {
							renglones = append(renglones, t)
						}
					}
				}
			}
		}
		if numero > 0 {
			paginas[numero] = strings.Join(renglones, "\n")
		}
	}
	return paginas, nil
}
