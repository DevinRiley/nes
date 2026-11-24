package frontend

import (
	"image"
	"image/color"
)

// A character is 8 font pixels square, each drawn as 2x2
const (
	fontScale = 2
	charSize  = 8 * fontScale
)

// drawText draws text with its top left at x and y. Characters the font
// doesn't have are drawn as question marks.
func drawText(m *image.RGBA, x, y int, text string, c color.RGBA) {
	for _, r := range text {
		i := int(r) - ' '
		if i < 0 || i >= len(font) {
			i = '?' - ' '
		}
		for row, bits := range font[i] {
			for column := 0; column < 8; column++ {
				if bits>>column&1 != 0 {
					left, top := x+column*fontScale, y+row*fontScale
					fillRect(m, left, top, fontScale, fontScale, c)
				}
			}
		}
		x += charSize
	}
}

// drawCentered draws text centered in the picture.
func drawCentered(m *image.RGBA, y int, text string, c color.RGBA) {
	drawText(m, (m.Rect.Dx()-len([]rune(text))*charSize)/2, y, text, c)
}

func fillRect(m *image.RGBA, x, y, width, height int, c color.RGBA) {
	for py := max(0, y); py < min(m.Rect.Dy(), y+height); py++ {
		for px := max(0, x); px < min(m.Rect.Dx(), x+width); px++ {
			m.SetRGBA(px, py, c)
		}
	}
}

// shorten cuts text to a number of characters, ending it with dots.
func shorten(text string, length int) string {
	runes := []rune(text)
	if len(runes) <= length {
		return text
	}
	return string(runes[:length-3]) + "..."
}
