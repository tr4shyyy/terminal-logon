package main

import (
	"image"
	"image/color"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/cellbuf"
	"github.com/muesli/termenv"
)

func compositeMenuPopup(background, popup string, theme appTheme, width, height, footerHeight int, centered bool) string {
	lines := strings.Split(background, "\n")
	if len(lines) > height {
		lines = lines[len(lines)-height:]
	}
	canvas := cellbuf.NewBuffer(width, height)
	cellbuf.SetContent(canvas, strings.Join(lines, "\n"))
	popupWidth, popupHeight := lipgloss.Size(popup)
	left := max(0, (width-popupWidth)/2)
	top := max(0, (height-footerHeight-popupHeight)/2)
	if centered {
		top = max(0, min((height-popupHeight)/2, height-footerHeight-popupHeight))
	}
	bounds := image.Rect(left, top, left+popupWidth, top+popupHeight)
	menu := cellbuf.NewBuffer(popupWidth, popupHeight)
	cellbuf.SetContent(menu, popup)
	rounded := menu.Cell(0, 0).Rune == '╭'

	if rounded && lipgloss.ColorProfile() == termenv.TrueColor {
		// Terminal cells are about twice as tall as they are wide.
		shadow := image.Rect(left+1, top+1, bounds.Max.X+3, bounds.Max.Y+2).
			Intersect(image.Rect(0, 0, width, height-footerHeight))
		for y := shadow.Min.Y; y < shadow.Max.Y; y++ {
			for x := shadow.Min.X; x < shadow.Max.X; x++ {
				if image.Pt(x, y).In(bounds) {
					continue
				}
				cell := *canvas.Cell(x, y)
				if cell.Width == 0 || x+cell.Width > shadow.Max.X {
					continue
				}
				falloff := max(0, x-bounds.Max.X) + 2*max(0, y-bounds.Max.Y)
				strength := min(4-falloff, min(2*(x-left), 2*(y-top)))
				if strength <= 0 {
					continue
				}
				if cell.Style.Bg == nil {
					cell.Style.Bg = theme.background
				}
				cell.Style.Bg = shadePopupBackdrop(cell.Style.Bg, strength)
				if cell.Rune != ' ' && cell.Rune != 0 {
					if cell.Style.Fg == nil {
						cell.Style.Fg = theme.foreground
					}
					cell.Style.Fg = shadePopupBackdrop(cell.Style.Fg, strength)
				}
				canvas.SetCell(x, y, &cell)
			}
		}
	}

	for y := 0; y < popupHeight && top+y < height; y++ {
		for x := 0; x < popupWidth && left+x < width; x++ {
			cell := *menu.Cell(x, y)
			if cell.Width == 0 || left+x+cell.Width > width {
				continue
			}
			// The outline sits in the middle of each cell, so filling any of
			// its cells would extend the popup background past the stroke.
			if rounded && (x == 0 || x == popupWidth-1 || y == 0 || y == popupHeight-1) {
				cell.Style.Bg = canvas.Cell(left+x, top+y).Style.Bg
			}
			canvas.SetCell(left+x, top+y, &cell)
		}
	}
	rows := make([]string, height)
	for y := range rows {
		_, rows[y] = cellbuf.RenderLine(canvas, y)
	}
	return strings.Join(rows, "\n")
}

func shadePopupBackdrop(c color.Color, strength int) color.RGBA {
	r, g, b, _ := c.RGBA()
	keep := uint32(100 - 6*strength)
	return color.RGBA{
		R: uint8((r >> 8) * keep / 100),
		G: uint8((g >> 8) * keep / 100),
		B: uint8((b >> 8) * keep / 100),
		A: 255,
	}
}
