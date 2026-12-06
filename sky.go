package main

// The sky banner: frames of the weather drawn with golang.org/x/image/vector, looped by the add-on
// swapping which one the page's image block names. Every motion is a whole number of repeats over its
// loop, so a loop has no jump.

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"golang.org/x/image/vector"
)

const (
	// SkyW and SkyH are a frame's size as it is put.
	SkyW, SkyH = 640, 160
	// Frames is how many frames a look has. The screen keeps about 12 MB of an add-on's pictures as it
	// draws them, and on an Echo Show 8 the banner is drawn about 1240 × 345 (1.7 MB): six frames, and
	// the forecast's icons, stay decoded, so the loop plays without the device making any again.
	Frames = 6
	// IconSize is a forecast icon's side.
	IconSize = 64
)

// Look is how a weather condition is drawn: what is in the sky, and how fast it plays.
type Look struct {
	Key   string // the frames' cache key: the look's name and day or night
	Sky   [2]color.NRGBA
	Hills [2]color.NRGBA

	Sun, Moon, Stars bool
	Clouds           []cloud
	CloudCol         [2]color.NRGBA // body, underside
	CloudSway        float64        // pixels either way over the loop

	Rain, Snow, Wisps, Fog int  // how many drops, flakes, gusts and fog bands
	Hail                   bool // the flakes fall fast, as pellets
	Lightning              bool

	FPS int
	Seq []int // the frames in the order played, looped
}

type cloud struct{ x, y, s, phase float64 }

func rgb(r, g, b uint8) color.NRGBA { return color.NRGBA{r, g, b, 255} }

func rgba(r, g, b, a uint8) color.NRGBA { return color.NRGBA{r, g, b, a} }

var (
	cloudsFew  = []cloud{{430, 58, 22, 0}, {560, 96, 16, 0.35}, {290, 104, 13, 0.7}}
	cloudsMany = []cloud{{70, 52, 20, 0.1}, {215, 78, 26, 0.6}, {380, 48, 24, 0.3}, {520, 86, 25, 0.85}, {625, 46, 20, 0.45}, {300, 112, 15, 0.2}}
	cloudsDark = []cloud{{40, 40, 24, 0.1}, {170, 30, 28, 0.6}, {320, 42, 26, 0.3}, {470, 28, 28, 0.85}, {610, 40, 25, 0.45}}
)

// LookFor is the look of a Home Assistant weather condition, by day or by night.
func LookFor(condition string, night bool) Look {
	l := Look{Key: Kind(condition), FPS: 3}
	day := !night
	pick := func(d, n [2]color.NRGBA) [2]color.NRGBA {
		if night {
			return n
		}
		return d
	}
	clearSky := pick([2]color.NRGBA{rgb(34, 104, 206), rgb(148, 204, 250)}, [2]color.NRGBA{rgb(7, 11, 34), rgb(36, 48, 92)})
	greySky := pick([2]color.NRGBA{rgb(92, 112, 138), rgb(176, 190, 206)}, [2]color.NRGBA{rgb(18, 22, 36), rgb(52, 58, 78)})
	rainSky := pick([2]color.NRGBA{rgb(62, 76, 96), rgb(128, 142, 160)}, [2]color.NRGBA{rgb(12, 16, 28), rgb(40, 46, 64)})
	stormSky := pick([2]color.NRGBA{rgb(30, 32, 52), rgb(78, 80, 104)}, [2]color.NRGBA{rgb(6, 6, 16), rgb(30, 30, 50)})
	snowSky := pick([2]color.NRGBA{rgb(140, 160, 184), rgb(214, 224, 236)}, [2]color.NRGBA{rgb(30, 38, 60), rgb(76, 88, 116)})
	white := pick([2]color.NRGBA{rgb(250, 252, 255), rgb(196, 210, 228)}, [2]color.NRGBA{rgb(120, 130, 156), rgb(76, 84, 108)})
	grey := pick([2]color.NRGBA{rgb(206, 214, 226), rgb(150, 162, 180)}, [2]color.NRGBA{rgb(76, 84, 104), rgb(50, 56, 74)})
	dark := pick([2]color.NRGBA{rgb(112, 120, 140), rgb(72, 78, 98)}, [2]color.NRGBA{rgb(44, 46, 62), rgb(26, 28, 40)})
	l.Hills = pick([2]color.NRGBA{rgb(58, 116, 86), rgb(36, 88, 64)}, [2]color.NRGBA{rgb(16, 28, 38), rgb(9, 17, 25)})
	l.CloudSway = 10

	sunOrMoon := func() {
		l.Sun, l.Moon, l.Stars = day, night, night
	}
	switch l.Key {
	case "clear":
		l.Sky = clearSky
		sunOrMoon()
	case "partly":
		l.Sky = clearSky
		sunOrMoon()
		l.Clouds, l.CloudCol = cloudsFew, white
	case "windy":
		l.Sky = clearSky
		if condition == "windy-variant" {
			l.Sky = greySky
		}
		l.Clouds, l.CloudCol, l.Wisps, l.FPS = cloudsFew, white, 9, 6
		l.CloudSway = 18
	case "fog":
		l.Sky, l.Clouds, l.CloudCol, l.Fog = greySky, cloudsFew, grey, 6
	case "rain", "pouring":
		l.Sky, l.Clouds, l.CloudCol, l.Rain, l.FPS = rainSky, cloudsDark, dark, 80, 6
		l.CloudSway = 4
		if l.Key == "pouring" {
			l.Rain = 190
		}
	case "snow":
		l.Sky, l.Clouds, l.CloudCol, l.Snow, l.FPS = snowSky, cloudsDark, grey, 110, 6
		l.CloudSway = 4
		l.Hills = pick([2]color.NRGBA{rgb(228, 234, 242), rgb(204, 214, 228)}, [2]color.NRGBA{rgb(92, 102, 128), rgb(70, 80, 104)})
	case "sleet":
		l.Sky, l.Clouds, l.CloudCol, l.Rain, l.Snow, l.FPS = rainSky, cloudsDark, dark, 60, 50, 6
		l.CloudSway = 4
		l.Hail = condition == "hail"
	case "storm":
		l.Sky, l.Clouds, l.CloudCol, l.Lightning, l.FPS = stormSky, cloudsDark, dark, true, 6
		l.CloudSway = 4
		if condition == "lightning-rainy" {
			l.Rain = 140
		}
	default: // cloudy, exceptional, and anything not known
		l.Sky, l.Clouds, l.CloudCol = greySky, cloudsMany, grey
	}
	if night {
		l.Key += "_night"
	} else {
		l.Key += "_day"
	}
	if condition == "hail" || condition == "lightning-rainy" || condition == "windy-variant" {
		l.Key += "_" + condition
	}
	l.Seq = seqFor(l)
	return l
}

// Kind is the look a Home Assistant weather condition is drawn with.
func Kind(condition string) string {
	switch condition {
	case "sunny", "clear-night":
		return "clear"
	case "partlycloudy", "partlycloudy-night":
		return "partly"
	case "windy", "windy-variant":
		return "windy"
	case "fog":
		return "fog"
	case "rainy":
		return "rain"
	case "pouring":
		return "pouring"
	case "snowy":
		return "snow"
	case "snowy-rainy", "hail":
		return "sleet"
	case "lightning", "lightning-rainy":
		return "storm"
	}
	return "cloudy"
}

// loopFrames is how many frames a look's own loop has: a storm keeps its last two for the flash.
func loopFrames(l Look) int {
	if l.Lightning {
		return Frames - 2
	}
	return Frames
}

// stormLoops is how many times a storm plays its rain between flashes: at 6 frames a second a flash
// comes about every 3 seconds, far under the 3 a second that is the limit for people sensitive to
// flashing light.
const stormLoops = 4

// seqFor is the order a look's frames play in. A storm plays its rain stormLoops times through, flashes
// once (its last two frames, bright then fading, drawn at the rain's first two places), and goes on
// from the rain's third.
func seqFor(l Look) []int {
	n := loopFrames(l)
	var seq []int
	for i := range n {
		seq = append(seq, i)
	}
	if !l.Lightning {
		return seq
	}
	loop := seq
	for range stormLoops - 1 {
		seq = append(seq, loop...)
	}
	seq = append(seq, n, n+1)
	for i := 2; i < n; i++ {
		seq = append(seq, i)
	}
	return seq
}

// Frame draws frame i of the look.
func Frame(l Look, i int) *image.RGBA {
	if name := photoName(l); name != "" {
		return photoFrame(l, name, i)
	}
	img := image.NewRGBA(image.Rect(0, 0, SkyW, SkyH))
	n := loopFrames(l)
	flash := 0.0
	at := i
	if i >= n { // a storm's flash
		at = i - n
		flash = []float64{0.42, 0.18}[i-n]
	}
	t := float64(at) / float64(n)

	gradient(img, l.Sky[0], l.Sky[1])
	if l.Stars {
		stars(img, t)
	}
	if l.Sun {
		sun(img, 118, 64, 30, t)
	}
	if l.Moon {
		moon(img, 118, 60, 26)
	}
	if flash > 0 {
		wash(img, color.NRGBA{225, 230, 255, 255}, flash)
		bolt(img, 300, flash)
	}
	if l.Rain > 0 {
		rain(img, l.Rain, t)
	}
	if l.Snow > 0 {
		snow(img, l.Snow, t, l.Hail)
	}
	sway := l.CloudSway
	for _, c := range l.Clouds {
		dx := sway * math.Sin(2*math.Pi*(t+c.phase))
		under, body := l.CloudCol[1], l.CloudCol[0]
		if flash > 0 {
			under, body = mix(under, rgb(235, 238, 255), flash), mix(body, rgb(245, 246, 255), flash)
		}
		puff(img, c.x+dx, c.y+c.s*0.2, c.s, under)
		puff(img, c.x+dx, c.y, c.s, body)
	}
	if l.Fog > 0 {
		fog(img, l.Fog, t)
	}
	if l.Wisps > 0 {
		wisps(img, l.Wisps, t)
	}
	hills(img, l.Hills)
	return img
}

// Icon draws a forecast day's icon for a condition, by day, on a clear background.
func Icon(condition string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, IconSize, IconSize))
	cloudW, cloudG := rgb(236, 242, 250), rgb(170, 182, 200)
	cloudD := rgb(128, 138, 158)
	drop := func(n int, col color.NRGBA) {
		for k := range n {
			x := 20 + float64(k)*11
			streak(img, x, 46, x-3, 58, 2.2, col)
		}
	}
	switch Kind(condition) {
	case "clear":
		if condition == "clear-night" {
			moon(img, 32, 32, 17)
		} else {
			sun(img, 32, 32, 13, 0)
		}
	case "partly":
		if condition == "partlycloudy-night" { // the hourly helper's partly cloudy after dark
			moon(img, 24, 24, 12)
		} else {
			sun(img, 24, 24, 10, 0)
		}
		puff(img, 38, 40, 9, cloudG)
		puff(img, 38, 37, 9, cloudW)
	case "windy":
		puff(img, 30, 26, 9, cloudW)
		for k, y := range []float64{40, 48, 56} {
			streak(img, 10+float64(k)*4, y, 52-float64(k)*6, y, 2.4, rgba(220, 232, 245, 230))
		}
	case "fog":
		puff(img, 32, 24, 10, cloudG)
		for _, y := range []float64{40, 48, 56} {
			streak(img, 12, y, 52, y, 4, rgba(200, 208, 220, 230))
		}
	case "rain", "pouring":
		puff(img, 32, 28, 10, cloudD)
		puff(img, 32, 25, 10, cloudG)
		drop(3, rgb(120, 190, 255))
	case "snow":
		puff(img, 32, 28, 10, cloudG)
		puff(img, 32, 25, 10, cloudW)
		for k := range 3 {
			disc(img, 21+float64(k)*11, 51+float64(k%2)*5, 3, rgb(255, 255, 255))
		}
	case "sleet":
		puff(img, 32, 28, 10, cloudD)
		puff(img, 32, 25, 10, cloudG)
		streak(img, 22, 46, 19, 58, 2.2, rgb(120, 190, 255))
		disc(img, 33, 53, 3, rgb(255, 255, 255))
		streak(img, 44, 46, 41, 58, 2.2, rgb(120, 190, 255))
	case "storm":
		puff(img, 32, 26, 10, cloudD)
		puff(img, 32, 23, 10, cloudG)
		poly(img, rgb(255, 214, 80), 34, 34, 25, 48, 32, 48, 27, 62, 42, 44, 35, 44)
	default:
		puff(img, 24, 30, 7, cloudG)
		puff(img, 38, 38, 10, cloudD)
		puff(img, 38, 35, 10, cloudW)
	}
	return img
}

// IconConditions are the conditions a forecast icon is drawn for: one per icon name.
var IconConditions = []string{"sunny", "clear-night", "partlycloudy", "partlycloudy-night", "cloudy", "fog", "rainy", "pouring",
	"snowy", "snowy-rainy", "lightning", "windy"}

// IconName is the image name of a condition's icon.
func IconName(condition string) string {
	k := Kind(condition)
	switch condition {
	case "clear-night":
		k = "night"
	case "partlycloudy-night":
		k = "partly_night"
	}
	if k == "pouring" {
		k = "rain"
	}
	return "icon_" + k
}

// --- drawing ---

func gradient(img *image.RGBA, top, bottom color.NRGBA) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		c := mix(top, bottom, float64(y)/float64(b.Dy()-1))
		for x := b.Min.X; x < b.Max.X; x++ {
			img.SetRGBA(x, y, color.RGBA{c.R, c.G, c.B, 255})
		}
	}
}

func mix(a, b color.NRGBA, u float64) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*u)) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

// blend lays col over the pixel at x, y with coverage a (0 to 1), times col's own alpha.
func blend(img *image.RGBA, x, y int, col color.NRGBA, a float64) {
	if !(image.Point{x, y}.In(img.Bounds())) || a <= 0 {
		return
	}
	a = math.Min(a, 1) * float64(col.A) / 255
	p := img.PixOffset(x, y)
	d := img.Pix[p : p+4]
	for k, s := range []uint8{col.R, col.G, col.B} {
		d[k] = uint8(math.Round(float64(d[k])*(1-a) + float64(s)*a))
	}
	d[3] = uint8(math.Round(float64(d[3])*(1-a) + 255*a))
}

func wash(img *image.RGBA, col color.NRGBA, a float64) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			blend(img, x, y, col, a)
		}
	}
}

// glow is a soft round light at cx, cy, fading out to radius r.
func glow(img *image.RGBA, cx, cy, r float64, col color.NRGBA, peak float64) {
	b := img.Bounds()
	if b.Dx() < SkyW { // an icon: the glow fades out before the picture's edge
		r = math.Min(r, math.Min(math.Min(cx, cy), math.Min(float64(b.Dx())-cx, float64(b.Dy())-cy))-1)
	}
	for y := int(cy - r); y <= int(cy+r); y++ {
		for x := int(cx - r); x <= int(cx+r); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) / r
			if d < 1 {
				blend(img, x, y, col, peak*(1-d)*(1-d))
			}
		}
	}
}

// pen draws a path: first only noting how far it reaches, then into a rasterizer of just that box, so
// a small shape costs only its own pixels.
type pen struct {
	z                      *vector.Rasterizer
	ox, oy                 float32
	minX, minY, maxX, maxY float32
}

func (p *pen) note(x, y float32) {
	p.minX, p.minY = min(p.minX, x), min(p.minY, y)
	p.maxX, p.maxY = max(p.maxX, x), max(p.maxY, y)
}

func (p *pen) MoveTo(x, y float32) {
	if p.z == nil {
		p.note(x, y)
		return
	}
	p.z.MoveTo(x-p.ox, y-p.oy)
}

func (p *pen) LineTo(x, y float32) {
	if p.z == nil {
		p.note(x, y)
		return
	}
	p.z.LineTo(x-p.ox, y-p.oy)
}

func (p *pen) CubeTo(ax, ay, bx, by, x, y float32) {
	if p.z == nil {
		p.note(ax, ay)
		p.note(bx, by)
		p.note(x, y)
		return
	}
	p.z.CubeTo(ax-p.ox, ay-p.oy, bx-p.ox, by-p.oy, x-p.ox, y-p.oy)
}

func (p *pen) ClosePath() {
	if p.z != nil {
		p.z.ClosePath()
	}
}

func fill(img *image.RGBA, col color.NRGBA, path func(z *pen)) {
	big := float32(math.MaxFloat32)
	p := &pen{minX: big, minY: big, maxX: -big, maxY: -big}
	path(p)
	r := image.Rect(int(math.Floor(float64(p.minX)))-1, int(math.Floor(float64(p.minY)))-1,
		int(math.Ceil(float64(p.maxX)))+1, int(math.Ceil(float64(p.maxY)))+1).Intersect(img.Bounds())
	if r.Empty() {
		return
	}
	p.z, p.ox, p.oy = vector.NewRasterizer(r.Dx(), r.Dy()), float32(r.Min.X), float32(r.Min.Y)
	path(p)
	p.z.Draw(img, r, image.NewUniform(col), image.Point{})
}

func circlePath(z *pen, cx, cy, r float64) {
	const k = 0.5522847498
	x, y, rr := float32(cx), float32(cy), float32(r)
	kr := float32(k * r)
	z.MoveTo(x+rr, y)
	z.CubeTo(x+rr, y+kr, x+kr, y+rr, x, y+rr)
	z.CubeTo(x-kr, y+rr, x-rr, y+kr, x-rr, y)
	z.CubeTo(x-rr, y-kr, x-kr, y-rr, x, y-rr)
	z.CubeTo(x+kr, y-rr, x+rr, y-kr, x+rr, y)
	z.ClosePath()
}

func disc(img *image.RGBA, cx, cy, r float64, col color.NRGBA) {
	fill(img, col, func(z *pen) { circlePath(z, cx, cy, r) })
}

func poly(img *image.RGBA, col color.NRGBA, xy ...float64) {
	fill(img, col, func(z *pen) {
		z.MoveTo(float32(xy[0]), float32(xy[1]))
		for k := 2; k+1 < len(xy); k += 2 {
			z.LineTo(float32(xy[k]), float32(xy[k+1]))
		}
		z.ClosePath()
	})
}

// streak is a line from x0, y0 to x1, y1 of width w with round ends.
func streak(img *image.RGBA, x0, y0, x1, y1, w float64, col color.NRGBA) {
	dx, dy := x1-x0, y1-y0
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := -dy/l*w/2, dx/l*w/2
	fill(img, col, func(z *pen) {
		z.MoveTo(float32(x0+nx), float32(y0+ny))
		z.LineTo(float32(x1+nx), float32(y1+ny))
		z.LineTo(float32(x1-nx), float32(y1-ny))
		z.LineTo(float32(x0-nx), float32(y0-ny))
		z.ClosePath()
		circlePath(z, x0, y0, w/2)
		circlePath(z, x1, y1, w/2)
	})
}

// puff is a cloud centred on cx, cy, s its scale (about a third of its width).
func puff(img *image.RGBA, cx, cy, s float64, col color.NRGBA) {
	fill(img, col, func(z *pen) {
		for _, c := range [][3]float64{{-1.15, 0.25, 0.75}, {-0.45, -0.3, 1.0}, {0.45, -0.5, 1.15}, {1.25, 0.1, 0.8}} {
			circlePath(z, cx+c[0]*s, cy+c[1]*s, c[2]*s)
		}
		// a flat foot from the first circle's middle to the last's
		x0, x1 := float32(cx-1.15*s), float32(cx+1.25*s)
		y0, y1 := float32(cy-0.1*s), float32(cy+0.95*s)
		z.MoveTo(x0, y0)
		z.LineTo(x1, y0)
		z.LineTo(x1, y1-float32(0.05*s))
		z.LineTo(x0, y1-float32(0.05*s))
		z.ClosePath()
		circlePath(z, cx-1.15*s, cy+0.25*s, 0.75*s)
	})
}

func sun(img *image.RGBA, cx, cy, r, t float64) {
	glow(img, cx, cy, r*3.2, rgb(255, 236, 160), 0.55)
	rays := 12
	for k := range rays {
		a := 2*math.Pi*float64(k)/float64(rays) + 2*math.Pi/float64(rays)*t
		in, out := r*1.3, r*1.75
		if k%2 == 1 {
			out = r * 1.55
		}
		half := 0.09
		poly(img, rgba(255, 206, 84, 235),
			cx+in*math.Cos(a-half), cy+in*math.Sin(a-half),
			cx+out*math.Cos(a), cy+out*math.Sin(a),
			cx+in*math.Cos(a+half), cy+in*math.Sin(a+half))
	}
	disc(img, cx, cy, r, rgb(255, 212, 84))
	disc(img, cx-r*0.18, cy-r*0.18, r*0.72, rgb(255, 228, 128))
}

// moon is a crescent, lit from the right, with a faint glow.
func moon(img *image.RGBA, cx, cy, r float64) {
	glow(img, cx, cy, r*3, rgb(200, 210, 255), 0.28)
	ox, oy, or := cx-r*0.55, cy-r*0.3, r*0.95
	for y := int(cy - r - 1); y <= int(cy+r+1); y++ {
		for x := int(cx - r - 1); x <= int(cx+r+1); x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			in := clamp(r - math.Hypot(px-cx, py-cy) + 0.5)
			out := clamp(or - math.Hypot(px-ox, py-oy) + 0.5)
			blend(img, x, y, rgb(244, 238, 214), in*(1-out))
		}
	}
}

func clamp(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func stars(img *image.RGBA, t float64) {
	rnd := rand.New(rand.NewPCG(7, 11))
	for range 55 {
		x, y := rnd.Float64()*SkyW, rnd.Float64()*(SkyH-40)
		phase, speed := rnd.Float64(), float64(1+rnd.IntN(2))
		size := 0.7 + rnd.Float64()*0.9
		if math.Hypot(x-118, y-60) < 60 {
			continue // not over the moon
		}
		b := 0.3 + 0.7*(0.5+0.5*math.Cos(2*math.Pi*(t*speed+phase)))
		disc(img, x, y, size, rgba(255, 255, 240, uint8(255*b)))
		if size > 1.4 {
			streak(img, x-4*b, y, x+4*b, y, 0.8, rgba(255, 255, 240, uint8(150*b)))
			streak(img, x, y-4*b, x, y+4*b, 0.8, rgba(255, 255, 240, uint8(150*b)))
		}
	}
}

// rain falls k heights a loop; a drop's x follows its height, so where it is depends only on its height
// in the loop and the loop has no jump.
func rain(img *image.RGBA, n int, t float64) {
	rnd := rand.New(rand.NewPCG(3, 5))
	const slant = 0.22
	for range n {
		x0, y0 := rnd.Float64()*(SkyW+60), rnd.Float64()*SkyH
		k := float64(1 + rnd.IntN(2))
		l := 10 + rnd.Float64()*10
		a := uint8(120 + rnd.IntN(90))
		y := math.Mod(y0+k*SkyH*t, SkyH)
		for _, yy := range []float64{y, y + SkyH} {
			x := x0 - slant*yy
			streak(img, x, yy-l, x-slant*l, yy, 1.4, rgba(214, 228, 255, a))
		}
	}
}

// snow falls through a pattern 80 pixels high, one pattern a loop, swaying as it falls.
func snow(img *image.RGBA, n int, t float64, hail bool) {
	rnd := rand.New(rand.NewPCG(9, 13))
	const tile = 80.0
	fall := 1.0
	if hail {
		fall = 4
	}
	for range n {
		x0, y0 := rnd.Float64()*SkyW, rnd.Float64()*tile
		r := 1.3 + rnd.Float64()*1.7
		if hail {
			r = 1.5 + rnd.Float64()*0.8
		}
		phase := rnd.Float64()
		y := math.Mod(y0+fall*tile*t, tile)
		x := x0 + 4*math.Sin(2*math.Pi*(t+phase))
		for yy := y - tile; yy < SkyH+tile; yy += tile {
			disc(img, x, yy, r, rgba(255, 255, 255, 230))
		}
	}
}

func wisps(img *image.RGBA, n int, t float64) {
	rnd := rand.New(rand.NewPCG(21, 4))
	span := float64(SkyW + 240)
	for range n {
		x0, y := rnd.Float64()*span, 20+rnd.Float64()*(SkyH-60)
		l := 70 + rnd.Float64()*90
		k := float64(1 + rnd.IntN(2))
		x := math.Mod(x0+k*span*t, span) - 120
		streak(img, x, y, x+l, y-l*0.04, 2, rgba(255, 255, 255, 110))
		streak(img, x+l*0.3, y+7, x+l*0.9, y+6, 1.4, rgba(255, 255, 255, 70))
	}
}

func fog(img *image.RGBA, n int, t float64) {
	rnd := rand.New(rand.NewPCG(17, 2))
	for k := range n {
		y := 46 + float64(k)*(SkyH-40)/float64(n)
		x0 := rnd.Float64()*SkyW - 120
		l := 260 + rnd.Float64()*240
		dx := 22 * math.Sin(2*math.Pi*(t+rnd.Float64()))
		streak(img, x0+dx, y, x0+dx+l, y, 16+rnd.Float64()*8, rgba(226, 230, 238, 90))
		streak(img, x0+dx+l*0.6-SkyW*0.5, y+10, x0+dx+l*1.4-SkyW*0.5, y+10, 12, rgba(226, 230, 238, 70))
	}
}

// bolt is a lightning bolt from the clouds near x, bright by how strong the flash is.
func bolt(img *image.RGBA, x, flash float64) {
	a := uint8(math.Min(255, 600*flash))
	pts := []float64{x, 30, x - 18, 70, x - 4, 72, x - 22, 118, x + 14, 64, x, 62, x + 14, 30}
	glow(img, x-4, 74, 60, rgb(220, 226, 255), flash)
	poly(img, rgba(255, 248, 214, a), pts...)
}

// hills are two rolling ridges along the foot of the banner.
func hills(img *image.RGBA, cols [2]color.NRGBA) {
	ridge := func(base, amp, f1, f2, ph float64, col color.NRGBA) {
		fill(img, col, func(z *pen) {
			z.MoveTo(0, SkyH)
			for x := 0.0; x <= SkyW; x += 8 {
				y := base + amp*math.Sin(x/SkyW*2*math.Pi*f1+ph) + amp*0.5*math.Sin(x/SkyW*2*math.Pi*f2+ph*2)
				z.LineTo(float32(x), float32(y))
			}
			z.LineTo(SkyW, SkyH)
			z.ClosePath()
		})
	}
	ridge(SkyH-20, 7, 1.3, 3.1, 0.6, cols[0])
	ridge(SkyH-9, 5, 0.9, 2.3, 2.2, cols[1])
}
