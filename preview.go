package main

// Previews: each look as an animated GIF at the speed the device plays it, and the icons on one sheet.

import (
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// PreviewConditions are the conditions the previews show, by day and by night.
var PreviewConditions = []string{"sunny", "partlycloudy", "cloudy", "fog", "rainy", "pouring", "snowy",
	"snowy-rainy", "lightning-rainy", "windy"}

// WritePreview writes the previews into dir.
// only, when not empty, names the looks to write ("clear_day,rain_night").
func WritePreview(dir, only string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, c := range PreviewConditions {
		for _, night := range []bool{false, true} {
			l := LookFor(c, night)
			if night && c == "sunny" {
				l = LookFor("clear-night", true)
			}
			if only != "" && !slices.Contains(strings.Split(only, ","), l.Key) {
				continue
			}
			if err := writeGIF(filepath.Join(dir, l.Key+".gif"), l); err != nil {
				return err
			}
		}
	}
	sheet := image.NewRGBA(image.Rect(0, 0, len(IconConditions)*(IconSize+16)+16, IconSize+32))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.RGBA{24, 28, 38, 255}), image.Point{}, draw.Src)
	for i, c := range IconConditions {
		at := image.Pt(16+i*(IconSize+16), 16)
		draw.Draw(sheet, image.Rectangle{at, at.Add(image.Pt(IconSize, IconSize))}, Icon(c), image.Point{}, draw.Over)
	}
	b, err := PNG(sheet)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "icons.png"), b, 0o644)
}

func writeGIF(path string, l Look) error {
	frames := make([]*image.RGBA, Frames)
	for i := range frames {
		frames[i] = Frame(l, i)
	}
	pal := palette(frames)
	g := &gif.GIF{}
	for _, i := range l.Seq {
		p := image.NewPaletted(frames[i].Bounds(), pal)
		draw.FloydSteinberg.Draw(p, p.Bounds(), frames[i], image.Point{})
		g.Image = append(g.Image, p)
		g.Delay = append(g.Delay, 100/l.FPS)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return gif.EncodeAll(f, g)
}

// palette is the 256 colors the frames use most, by 5 bits a channel.
func palette(frames []*image.RGBA) color.Palette {
	count := map[[3]uint8]int{}
	for _, f := range frames {
		for p := 0; p < len(f.Pix); p += 4 {
			count[[3]uint8{f.Pix[p] &^ 7, f.Pix[p+1] &^ 7, f.Pix[p+2] &^ 7}]++
		}
	}
	keys := make([][3]uint8, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool { return count[keys[a]] > count[keys[b]] })
	var pal color.Palette
	for _, k := range keys[:min(256, len(keys))] {
		pal = append(pal, color.RGBA{k[0] | 4, k[1] | 4, k[2] | 4, 255})
	}
	return pal
}
