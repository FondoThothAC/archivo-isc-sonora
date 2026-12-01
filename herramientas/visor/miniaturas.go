package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"os"
)

const anchoMiniatura = 360

// reducir achica una imagen promediando cada bloque de puntos.
func reducir(origen image.Image, ancho int) (*image.RGBA, error) {
	lim := origen.Bounds()
	if lim.Dx() < 1 || lim.Dy() < 1 {
		return nil, errors.New("imagen vacía")
	}
	ancho = min(ancho, lim.Dx())
	alto := max(1, lim.Dy()*ancho/lim.Dx())
	base := image.NewRGBA(image.Rect(0, 0, lim.Dx(), lim.Dy()))
	draw.Draw(base, base.Bounds(), origen, lim.Min, draw.Src)
	salida := image.NewRGBA(image.Rect(0, 0, ancho, alto))
	for y := range alto {
		y0, y1 := y*lim.Dy()/alto, max((y+1)*lim.Dy()/alto, y*lim.Dy()/alto+1)
		for x := range ancho {
			x0, x1 := x*lim.Dx()/ancho, max((x+1)*lim.Dx()/ancho, x*lim.Dx()/ancho+1)
			var suma [4]int
			for j := y0; j < y1; j++ {
				for i := x0; i < x1; i++ {
					p := base.Pix[j*base.Stride+i*4:]
					for k := range suma {
						suma[k] += int(p[k])
					}
				}
			}
			n := (y1 - y0) * (x1 - x0)
			for k := range suma {
				salida.Pix[y*salida.Stride+x*4+k] = uint8(suma[k] / n)
			}
		}
	}
	return salida, nil
}

func crearMiniatura(desde, hacia string) error {
	f, err := os.Open(desde)
	if err != nil {
		return fmt.Errorf("abrir portada: %w", err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		return fmt.Errorf("decodificar %s: %w", desde, err)
	}
	chica, err := reducir(img, anchoMiniatura)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, chica, &jpeg.Options{Quality: 80}); err != nil {
		return fmt.Errorf("codificar miniatura: %w", err)
	}
	return escribir(hacia, b.Bytes())
}
