// Package icon generates crisp 32x32 PNG smartcard tray icons in pure Go.
package icon

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// Kind identifies the visual tray icon status.
type Kind uint8

const (
	Idle   Kind = iota // No PIV card inserted
	Active             // PIV card inserted, healthy
	Warn               // Certificate expiring soon or low PIN retries
	Alert              // Certificate expired or PIN blocked
)

// PNG returns a 32x32 PNG smartcard icon for k.
func PNG(k Kind) []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	var body, border, chip color.NRGBA
	switch k {
	case Active:
		body = color.NRGBA{15, 23, 42, 255}
		border = color.NRGBA{56, 189, 248, 255}
		chip = color.NRGBA{245, 158, 11, 255}
	case Warn:
		body = color.NRGBA{45, 26, 3, 255}
		border = color.NRGBA{245, 158, 11, 255}
		chip = color.NRGBA{253, 224, 71, 255}
	case Alert:
		body = color.NRGBA{69, 10, 10, 255}
		border = color.NRGBA{239, 68, 68, 255}
		chip = color.NRGBA{252, 165, 165, 255}
	default: // Idle
		body = color.NRGBA{51, 65, 85, 180}
		border = color.NRGBA{148, 163, 184, 220}
		chip = color.NRGBA{148, 163, 184, 180}
	}

	// Draw rounded landscape card rectangle: x in [2..29], y in [6..25].
	for y := 6; y <= 25; y++ {
		for x := 2; x <= 29; x++ {
			if isCorner(x, y, 2, 29, 6, 25, 2) {
				continue
			}
			isEdge := x == 2 || x == 29 || y == 6 || y == 25 || isCorner(x, y, 3, 28, 7, 24, 1)
			if isEdge {
				img.SetNRGBA(x, y, border)
			} else {
				img.SetNRGBA(x, y, body)
			}
		}
	}

	// Draw gold contact chip: x in [6..12], y in [12..18].
	for y := 12; y <= 18; y++ {
		for x := 6; x <= 12; x++ {
			if x == 9 || y == 15 {
				img.SetNRGBA(x, y, body)
			} else {
				img.SetNRGBA(x, y, chip)
			}
		}
	}

	// Draw subtle printed lines on the right side.
	lineColor := color.NRGBA{border.R, border.G, border.B, 170}
	for x := 16; x <= 26; x++ {
		img.SetNRGBA(x, 12, lineColor)
		img.SetNRGBA(x, 15, lineColor)
	}
	for x := 16; x <= 23; x++ {
		img.SetNRGBA(x, 18, lineColor)
	}

	// Status dot in bottom-right corner for Active/Warn/Alert.
	if k != Idle {
		dot := color.NRGBA{34, 197, 94, 255}
		if k == Warn {
			dot = color.NRGBA{245, 158, 11, 255}
		} else if k == Alert {
			dot = color.NRGBA{239, 68, 68, 255}
		}
		for y := 21; y <= 27; y++ {
			for x := 24; x <= 30; x++ {
				dx, dy := x-27, y-24
				if dx*dx+dy*dy <= 9 {
					img.SetNRGBA(x, y, dot)
				}
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func isCorner(x, y, minX, maxX, minY, maxY, r int) bool {
	dx := 0
	if x < minX+r {
		dx = (minX + r) - x
	} else if x > maxX-r {
		dx = x - (maxX - r)
	}
	dy := 0
	if y < minY+r {
		dy = (minY + r) - y
	} else if y > maxY-r {
		dy = y - (maxY - r)
	}
	return dx > 0 && dy > 0 && dx+dy > r
}
