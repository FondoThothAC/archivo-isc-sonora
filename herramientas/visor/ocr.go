package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// umbralLetras: con menos letras que esto se intenta reconocer la imagen.
const umbralLetras = 80

func letras(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

type reconocedor func(ctx context.Context, imagen string) (string, error)

func tesseract(ctx context.Context, imagen string) (string, error) {
	ctx, cancelar := context.WithTimeout(ctx, 2*time.Minute)
	defer cancelar()
	var errores bytes.Buffer
	orden := exec.CommandContext(ctx, "tesseract", imagen, "stdout", "-l", "spa")
	orden.Stderr = &errores
	salida, err := orden.Output()
	if err != nil {
		return "", fmt.Errorf("tesseract en %s: %w: %s", filepath.Base(imagen), err, strings.TrimSpace(errores.String()))
	}
	return string(salida), nil
}

// elegirTexto usa el texto original; recurre al OCR solo si hace falta y
// aporta más. El resultado del OCR se guarda aparte para no repetirlo.
func elegirTexto(ctx context.Context, original, imagen, cache string, ocr reconocedor) (texto, origen string, err error) {
	origen = "original"
	if original == "" {
		origen = "ninguno"
	}
	if letras(original) >= umbralLetras || imagen == "" {
		return original, origen, nil
	}
	guardado, err := os.ReadFile(cache)
	if errors.Is(err, fs.ErrNotExist) {
		if ocr == nil {
			return original, origen, nil
		}
		reconocido, errOCR := ocr(ctx, imagen)
		if errOCR != nil {
			return original, origen, errOCR
		}
		guardado = []byte(reconocido)
		if err := escribir(cache, guardado); err != nil {
			return original, origen, err
		}
	} else if err != nil {
		return original, origen, fmt.Errorf("leer OCR guardado: %w", err)
	}
	var renglones []string
	for _, r := range strings.Split(string(guardado), "\n") {
		if r = limpiar(r); r != "" {
			renglones = append(renglones, r)
		}
	}
	if reconocido := strings.Join(renglones, "\n"); letras(reconocido) > letras(original) {
		return reconocido, "ocr", nil
	}
	return original, origen, nil
}
