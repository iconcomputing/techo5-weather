package main

// Photo skies: a still of the sky for a look (made with Higgsfield, shrunk to the banner's size and
// built into the add-on from skies/), with the weather's motion laid over it: the sun's glare breathing,
// rain falling in three depths, mist drifting, snow, and lightning. A look with no photo is drawn.

import (
	"embed"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
)

//go:embed skies/*.jpg
var skyFiles embed.FS

var (
	photoMu    sync.Mutex
	photoCache = map[string]*image.RGBA{}
)

// photoName is the photo a look uses: its kind and day or night ("rain_night"), or "" for none.
func photoName(l Look) string {
	parts := strings.SplitN(l.Key, "_", 3)
	if len(parts) < 2 {
		return ""
	}
	name := parts[0] + "_" + parts[1]
	if _, err := skyFiles.Open("skies/" + name + ".jpg"); err != nil {
		return ""
	}
	return name
}

// photo is a look's photo at the banner's size, decoded once.
func photo(name string) *image.RGBA {
	photoMu.Lock()
	defer photoMu.Unlock()
	if p, ok := photoCache[name]; ok {
		return p
	}
	f, err := skyFiles.Open("skies/" + name + ".jpg")
	if err != nil {
		return nil
	}
	defer f.Close()
	src, err := jpeg.Decode(f)
	if err != nil {
		return nil
	}
	p := fitTo(src, SkyW, SkyH)
	photoCache[name] = p
	return p
}

// fitTo scales src to cover w by h, cropped about its middle.
func fitTo(src image.Image, w, h int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	crop := b
	if sw*h > sh*w { // wider than the banner: crop its sides
		cw := sh * w / h
		crop.Min.X += (sw - cw) / 2
		crop.Max.X = crop.Min.X + cw
	} else {
		ch := sw * h / w
		crop.Min.Y += (sh - ch) / 2
		crop.Max.Y = crop.Min.Y + ch
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, xdraw.Src, nil)
	return dst
}

// Shrink writes every photo in from (PNG or JPEG, any size) as a banner-sized JPEG in to: what the
// add-on builds in. The full-size photos stay in skies/source.
func Shrink(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
			continue
		}
		f, err := os.Open(filepath.Join(from, e.Name()))
		if err != nil {
			return err
		}
		src, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			return err
		}
		// Twice the banner's size, so a later, sharper screen loses nothing; the add-on scales it down.
		out, err := os.Create(filepath.Join(to, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))+".jpg"))
		if err != nil {
			return err
		}
		err = jpeg.Encode(out, fitTo(src, 2*SkyW, 2*SkyH), &jpeg.Options{Quality: 90})
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// brightest is where a photo's sun is: the middle of its brightest patch in the top two thirds.
func brightest(p *image.RGBA) (float64, float64) {
	best, bx, by := -1.0, 0, 0
	const r = 6
	for y := r; y < SkyH*2/3; y += 2 {
		for x := r; x < SkyW-r; x += 2 {
			sum := 0.0
			for dy := -r; dy <= r; dy += 3 {
				for dx := -r; dx <= r; dx += 3 {
					o := p.PixOffset(x+dx, y+dy)
					sum += float64(p.Pix[o]) + float64(p.Pix[o+1]) + float64(p.Pix[o+2])
				}
			}
			if sum > best {
				best, bx, by = sum, x, y
			}
		}
	}
	return float64(bx), float64(by)
}

// photoFrame is frame i of a look with a photo.
func photoFrame(l Look, name string, i int) *image.RGBA {
	base := photo(name)
	img := image.NewRGBA(base.Bounds())
	copy(img.Pix, base.Pix)
	n := loopFrames(l)
	flash := 0.0
	at := i
	if i >= n {
		at = i - n
		flash = []float64{0.38, 0.16}[i-n]
	}
	t := float64(at) / float64(n)

	// The light over the whole sky shifts slowly, as clouds move: more in a wind.
	sway := 30.0
	if l.Wisps > 0 {
		sway = 70
	}
	shimmer(img, t, sway, 0.07)
	if l.Sun {
		x, y := brightest(base)
		glare(img, x, y, t)
	}
	if l.Moon {
		x, y := brightest(base)
		pulse := 0.5 + 0.5*math.Sin(2*math.Pi*t)
		glow(img, x, y, 46, rgb(220, 228, 255), 0.10+0.08*pulse)
	}
	if l.Stars && len(l.Clouds) == 0 {
		twinkle(img, base, t)
	}
	if l.Fog > 0 || l.Rain > 0 || l.Snow > 0 {
		strength := 0.16
		if l.Fog > 0 {
			strength = 0.42
		}
		mist(img, t, strength)
	}
	if flash > 0 {
		screen(img, color.NRGBA{205, 215, 255, 255}, flash)
	}
	if l.Rain > 0 {
		realRain(img, l.Rain, t)
	}
	if l.Snow > 0 {
		realSnow(img, l.Snow, t, l.Hail)
	}
	return img
}

// screen lightens the whole picture toward col, as a flash of light does: the dark parts most.
func screen(img *image.RGBA, col color.NRGBA, a float64) {
	c := [3]float64{float64(col.R), float64(col.G), float64(col.B)}
	for p := 0; p < len(img.Pix); p += 4 {
		for k := range 3 {
			d := float64(img.Pix[p+k])
			s := 255 - (255-d)*(255-c[k])/255 // screen
			img.Pix[p+k] = uint8(math.Round(d + (s-d)*a))
		}
	}
}

// glare is the sun breathing: a soft glow that swells and eases, and faint rays turning slowly.
func glare(img *image.RGBA, cx, cy, t float64) {
	pulse := 0.5 + 0.5*math.Sin(2*math.Pi*t)
	glow(img, cx, cy, 70+10*pulse, rgb(255, 250, 230), 0.22+0.12*pulse)
	glow(img, cx, cy, 22, rgb(255, 255, 250), 0.35+0.2*pulse)
	rays := 8
	for k := range rays {
		a := 2*math.Pi*float64(k)/float64(rays) + 2*math.Pi/float64(rays)*t
		l := 90.0
		if k%2 == 1 {
			l = 55
		}
		streak(img, cx+16*math.Cos(a), cy+16*math.Sin(a), cx+l*math.Cos(a), cy+l*math.Sin(a), 1.2,
			rgba(255, 252, 235, uint8(26+18*pulse)))
	}
}

// realRain falls in three depths: fine and slow far away, long and soft close by. Each streak is
// faint at its tail, as a drop blurred by its fall is.
func realRain(img *image.RGBA, n int, t float64) {
	rnd := rand.New(rand.NewPCG(3, 5))
	const slant = 0.12
	layers := []struct {
		share      float64
		k          float64 // heights a loop
		l0, l1, w  float64
		a0, a1     int
	}{
		{0.55, 2, 7, 11, 0.7, 45, 80},
		{0.35, 3, 13, 19, 1.0, 60, 105},
		{0.10, 4, 26, 38, 1.5, 45, 80},
	}
	for _, ly := range layers {
		for range int(float64(n) * ly.share * 1.6) {
			x0, y0 := rnd.Float64()*(SkyW+40), rnd.Float64()*SkyH
			l := ly.l0 + rnd.Float64()*(ly.l1-ly.l0)
			a := ly.a0 + rnd.IntN(ly.a1-ly.a0)
			y := math.Mod(y0+ly.k*SkyH*t, SkyH)
			for _, yy := range []float64{y, y + SkyH} {
				x := x0 - slant*yy
				// tail to head in three steps, each brighter
				for s := range 3 {
					f0, f1 := float64(s)/3, float64(s+1)/3
					streak(img, x+slant*l*(1-f0), yy-l*(1-f0), x+slant*l*(1-f1), yy-l*(1-f1), ly.w,
						rgba(205, 215, 230, uint8(float64(a)*(0.35+0.65*f1))))
				}
			}
		}
	}
}

// realSnow is soft flakes in two depths, the near ones larger and blurred.
func realSnow(img *image.RGBA, n int, t float64, hail bool) {
	rnd := rand.New(rand.NewPCG(9, 13))
	const tile = 80.0
	for i := range n {
		near := i%5 == 0
		x0, y0 := rnd.Float64()*SkyW, rnd.Float64()*tile
		r := 1.0 + rnd.Float64()*1.2
		fall := 1.0
		if near {
			r, fall = 2.4+rnd.Float64()*1.6, 2
		}
		if hail {
			fall *= 4
		}
		phase := rnd.Float64()
		y := math.Mod(y0+fall*tile*t, tile)
		x := x0 + 5*math.Sin(2*math.Pi*(t+phase))
		for yy := y - tile; yy < SkyH+tile; yy += tile {
			if near {
				glow(img, x, yy, r*1.8, rgb(255, 255, 255), 0.75)
			} else {
				disc(img, x, yy, r, rgba(255, 255, 255, 210))
			}
		}
	}
}

// mistField is soft noise that repeats across the banner's width, for mist to drift through.
var mistField = sync.OnceValue(func() []float64 {
	rnd := rand.New(rand.NewPCG(31, 7))
	field := make([]float64, SkyW*SkyH)
	for _, oct := range []struct {
		cells int
		amp   float64
	}{{4, 0.55}, {9, 0.3}, {20, 0.15}} {
		cw := oct.cells
		ch := max(2, oct.cells/3)
		grid := make([]float64, cw*ch)
		for k := range grid {
			grid[k] = rnd.Float64()
		}
		at := func(gx, gy int) float64 { return grid[(gy%ch)*cw+(gx%cw+cw)%cw] }
		for y := range SkyH {
			fy := float64(y) / SkyH * float64(ch-1)
			gy := int(fy)
			v := smooth(fy - float64(gy))
			for x := range SkyW {
				fx := float64(x) / SkyW * float64(cw)
				gx := int(fx)
				u := smooth(fx - float64(gx))
				top := at(gx, gy)*(1-u) + at(gx+1, gy)*u
				bot := at(gx, gy+1)*(1-u) + at(gx+1, gy+1)*u
				field[y*SkyW+x] += oct.amp * (top*(1-v) + bot*v)
			}
		}
	}
	return field
})

func smooth(u float64) float64 { return u * u * (3 - 2*u) }

// mist drifts the noise across the photo, thicker toward the ground.
func mist(img *image.RGBA, t, strength float64) {
	field := mistField()
	shift := 28 * math.Sin(2*math.Pi*t)
	col := rgb(214, 220, 230)
	for y := range SkyH {
		low := 0.35 + 0.65*float64(y)/SkyH
		for x := range SkyW {
			sx := int(math.Round(float64(x)+shift)) % SkyW
			if sx < 0 {
				sx += SkyW
			}
			v := field[y*SkyW+sx]
			a := clamp((v-0.45)*2.2) * strength * low
			blend(img, x, y, col, a)
		}
	}
}

// shimmer brightens and darkens the sky a little by soft patches that sway across it.
func shimmer(img *image.RGBA, t, sway, amount float64) {
	field := mistField()
	shift := sway * math.Sin(2*math.Pi*t)
	for y := range SkyH * 5 / 6 { // not the ground
		for x := range SkyW {
			sx := int(math.Round(float64(x)+shift)) % SkyW
			if sx < 0 {
				sx += SkyW
			}
			k := 1 + amount*(field[y*SkyW+sx]-0.5)*2
			o := img.PixOffset(x, y)
			for c := range 3 {
				img.Pix[o+c] = uint8(math.Max(0, math.Min(255, float64(img.Pix[o+c])*k)))
			}
		}
	}
}

// twinkle makes the photo's own stars twinkle: its small bright points, each dimming and brightening
// in its own time.
func twinkle(img, base *image.RGBA, t float64) {
	mx, my := brightest(base)
	lum := func(x, y int) float64 {
		o := base.PixOffset(x, y)
		return (float64(base.Pix[o]) + float64(base.Pix[o+1]) + float64(base.Pix[o+2])) / 3
	}
	for y := 2; y < SkyH*3/4; y++ {
		for x := 2; x < SkyW-2; x++ {
			l := lum(x, y)
			if l < 120 || math.Hypot(float64(x)-mx, float64(y)-my) < 40 {
				continue
			}
			// a point: brighter than everything around it
			if l < lum(x-2, y)+40 || l < lum(x+2, y)+40 || l < lum(x, y-2)+40 || l < lum(x, y+2)+40 {
				continue
			}
			phase := float64((x*7919+y*104729)%1000) / 1000
			b := 0.5 + 0.5*math.Cos(2*math.Pi*(t+phase))
			if b < 0.5 {
				blend(img, x, y, rgb(10, 14, 30), (0.5-b)*1.2) // dims
			} else {
				glow(img, float64(x)+0.5, float64(y)+0.5, 3.2, rgb(255, 255, 245), (b-0.5)*1.2)
			}
		}
	}
}
