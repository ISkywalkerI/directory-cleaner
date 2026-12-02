// Command iconc turns build/appicon.png into a 256x256 ICO for Windows.
// It is a build helper and is not part of the shipped program.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: iconc <source.png> <output.ico>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fail(err)
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		fail(err)
	}
	target := downscale(source, 256)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, target); err != nil {
		fail(err)
	}

	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, uint16(0))
	binary.Write(&ico, binary.LittleEndian, uint16(1))
	binary.Write(&ico, binary.LittleEndian, uint16(1))
	ico.Write([]byte{0, 0, 0, 0})
	binary.Write(&ico, binary.LittleEndian, uint16(1))
	binary.Write(&ico, binary.LittleEndian, uint16(32))
	binary.Write(&ico, binary.LittleEndian, uint32(pngData.Len()))
	binary.Write(&ico, binary.LittleEndian, uint32(22))
	ico.Write(pngData.Bytes())
	if err := os.WriteFile(os.Args[2], ico.Bytes(), 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %s (%d bytes)\n", os.Args[2], ico.Len())
}

func downscale(source image.Image, size int) image.Image {
	bounds := source.Bounds()
	output := image.NewRGBA(image.Rect(0, 0, size, size))
	scaleX := float64(bounds.Dx()) / float64(size)
	scaleY := float64(bounds.Dy()) / float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a uint64
			var count uint64
			startX := bounds.Min.X + int(float64(x)*scaleX)
			startY := bounds.Min.Y + int(float64(y)*scaleY)
			endX := bounds.Min.X + int(float64(x+1)*scaleX)
			endY := bounds.Min.Y + int(float64(y+1)*scaleY)
			if endX <= startX {
				endX = startX + 1
			}
			if endY <= startY {
				endY = startY + 1
			}
			for sy := startY; sy < endY && sy < bounds.Max.Y; sy++ {
				for sx := startX; sx < endX && sx < bounds.Max.X; sx++ {
					cr, cg, cb, ca := source.At(sx, sy).RGBA()
					r += uint64(cr)
					g += uint64(cg)
					b += uint64(cb)
					a += uint64(ca)
					count++
				}
			}
			if count == 0 {
				continue
			}
			output.SetRGBA(x, y, color.RGBA{
				R: uint8(r / count >> 8),
				G: uint8(g / count >> 8),
				B: uint8(b / count >> 8),
				A: uint8(a / count >> 8),
			})
		}
	}
	return output
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
