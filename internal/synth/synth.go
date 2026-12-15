// Package synth paints procedural pictures (gradients, shapes and
// patterns) for tests and the demo set, so no photograph is ever needed.
package synth

import (
	"image"
	"image/color"
	"math"
)

// rng is a small deterministic xorshift generator. The pictures must be
// identical on every run and platform; they need no cryptographic quality.
type rng struct{ s uint64 }

func newRNG(seed uint64) *rng { return &rng{s: seed*0x9E3779B97F4A7C15 + 1} }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

// float returns a value in [0, 1).
func (r *rng) float() float64 { return float64(r.next()>>11) / (1 << 53) }

// between returns a value in [lo, hi).
func (r *rng) between(lo, hi float64) float64 { return lo + (hi-lo)*r.float() }

// rgb is a floating-point color with channels from 0 to 1.
type rgb struct{ r, g, b float64 }

func hex(v uint32) rgb {
	return rgb{float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255}
}

func mix(a, b rgb, t float64) rgb {
	t = clamp(t)
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

func (c rgb) scale(k float64) rgb { return rgb{c.r * k, c.g * k, c.b * k} }

func (c rgb) rgba() color.RGBA {
	return color.RGBA{byte8(c.r), byte8(c.g), byte8(c.b), 255}
}

func byte8(v float64) uint8 { return uint8(math.Round(clamp(v) * 255)) }

func clamp(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func smooth(e0, e1, x float64) float64 {
	t := clamp((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// paint fills a w×h image from a shader that receives coordinates
// normalised to [0, 1] on both axes.
func paint(w, h int, shade func(x, y float64) rgb) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for py := range h {
		y := (float64(py) + 0.5) / float64(h)
		for px := range w {
			x := (float64(px) + 0.5) / float64(w)
			m.SetRGBA(px, py, shade(x, y).rgba())
		}
	}
	return m
}

// Scene is one procedural picture that can be drawn at any size.
type Scene struct {
	Name string
	Draw func(w, h int) *image.RGBA
}

// Scenes returns the procedural pictures used by the demo set. Each one has
// a different large-scale structure so their perceptual hashes stay far
// apart.
func Scenes() []Scene {
	return []Scene{
		{"aurora-veil", aurora},
		{"desert-dunes", dunes},
		{"orbit-checker", orbitChecker},
		{"tidal-rings", rings},
		{"alpine-ridge", ridge},
		{"mosaic-tiles", func(w, h int) *image.RGBA { return mosaic(w, h, 3) }},
		{"plasma-bloom", plasma},
		{"neon-skyline", skyline},
		{"bubble-field", func(w, h int) *image.RGBA { return bubbles(w, h, 11) }},
		{"spiral-galaxy", spiral},
		{"prism-shards", func(w, h int) *image.RGBA { return shards(w, h, 5) }},
		{"sunset-stripes", stripes},
		{"moon-phases", moons},
		{"mosaic-garden", func(w, h int) *image.RGBA { return mosaic(w, h, 41) }},
		{"bubble-night", func(w, h int) *image.RGBA { return bubbles(w, h, 97) }},
		{"prism-dusk", func(w, h int) *image.RGBA { return shards(w, h, 23) }},
	}
}

func aurora(w, h int) *image.RGBA {
	sky0, sky1 := hex(0x0b0630), hex(0x1d1b5e)
	green, pink := hex(0x46f2b0), hex(0xff6fd8)
	return paint(w, h, func(x, y float64) rgb {
		c := mix(sky0, sky1, y)
		band := 0.35 + 0.12*math.Sin(x*7.0) + 0.05*math.Sin(x*19.0)
		d := math.Abs(y - band)
		c = mix(c, green, (1-smooth(0, 0.16, d))*0.9)
		band2 := 0.58 + 0.08*math.Sin(x*5.0+1.7)
		c = mix(c, pink, (1-smooth(0, 0.07, math.Abs(y-band2)))*0.7)
		return c
	})
}

func dunes(w, h int) *image.RGBA {
	sky, sun := hex(0xffd6a0), hex(0xfff4d6)
	layers := []rgb{hex(0xe8a65d), hex(0xc97c3a), hex(0x9a5524), hex(0x6b3415)}
	return paint(w, h, func(x, y float64) rgb {
		c := mix(sky, hex(0xff9e7a), y*1.4)
		if math.Hypot(x-0.75, y-0.22) < 0.1 {
			c = sun
		}
		for i, l := range layers {
			fi := float64(i)
			top := 0.45 + fi*0.13 + 0.05*math.Sin(x*(4+fi*1.3)+fi*2.1)
			if y > top {
				c = l
			}
		}
		return c
	})
}

func orbitChecker(w, h int) *image.RGBA {
	a, b := hex(0x2a1f6b), hex(0xd9d4ff)
	return paint(w, h, func(x, y float64) rgb {
		c := a
		if (int(x*8)+int(y*6))%2 == 0 {
			c = b
		}
		r := math.Hypot((x-0.5)*1.33, y-0.5)
		if r < 0.28 {
			c = mix(hex(0xff5fa2), hex(0x7a2cff), r/0.28)
		}
		return c
	})
}

func rings(w, h int) *image.RGBA {
	deep, foam := hex(0x032b4a), hex(0x8ff0ff)
	return paint(w, h, func(x, y float64) rgb {
		r := math.Hypot((x-0.32)*1.33, y-0.62)
		t := 0.5 + 0.5*math.Sin(r*34)
		return mix(deep, foam, t*smooth(1.0, 0.1, r))
	})
}

func ridge(w, h int) *image.RGBA {
	r := newRNG(7)
	const n = 64
	heights := make([]float64, n+1)
	for i := range heights {
		heights[i] = 0.35 + 0.25*math.Sin(float64(i)/n*math.Pi*1.6+0.4) + r.between(-0.04, 0.04)
	}
	sky0, sky1 := hex(0x6fb7ff), hex(0xe6f3ff)
	rock, snow := hex(0x3b3f5c), hex(0xf7f9ff)
	return paint(w, h, func(x, y float64) rgb {
		i := int(x * n)
		f := x*n - float64(i)
		top := heights[i]*(1-f) + heights[min(i+1, n)]*f
		if y < top {
			return mix(sky0, sky1, y/top)
		}
		if y < top+0.06 && top < 0.4 {
			return snow
		}
		return mix(rock, hex(0x1d2033), (y-top)*1.5)
	})
}

func mosaic(w, h int, seed uint64) *image.RGBA {
	r := newRNG(seed)
	const cols, rows = 6, 4
	pal := []rgb{hex(0xff6b6b), hex(0xffd93d), hex(0x6bcB77), hex(0x4d96ff), hex(0x1b1a55), hex(0xf8f5f0), hex(0x9b5de5)}
	cells := make([]rgb, cols*rows)
	for i := range cells {
		cells[i] = pal[r.next()%uint64(len(pal))]
	}
	return paint(w, h, func(x, y float64) rgb {
		cx, cy := min(int(x*cols), cols-1), min(int(y*rows), rows-1)
		fx, fy := x*cols-float64(cx), y*rows-float64(cy)
		if fx < 0.06 || fy < 0.06 {
			return hex(0x22223b)
		}
		return cells[cy*cols+cx]
	})
}

func plasma(w, h int) *image.RGBA {
	return paint(w, h, func(x, y float64) rgb {
		v := math.Sin(x*6) + math.Sin(y*5+x*3) + math.Sin(math.Hypot(x-0.7, y-0.3)*12)
		t := (v + 3) / 6
		return rgb{0.5 + 0.5*math.Sin(t*6.28), 0.3 + 0.3*math.Sin(t*6.28+2), 0.6 + 0.4*math.Sin(t*6.28+4)}
	})
}

func skyline(w, h int) *image.RGBA {
	r := newRNG(19)
	type tower struct{ x0, x1, top float64 }
	var towers []tower
	for x := 0.0; x < 1; {
		wd := r.between(0.05, 0.11)
		towers = append(towers, tower{x, x + wd, r.between(0.3, 0.7)})
		x += wd + r.between(0.0, 0.02)
	}
	dusk0, dusk1 := hex(0x2b1055), hex(0xff7eb3)
	return paint(w, h, func(x, y float64) rgb {
		c := mix(dusk0, dusk1, y*1.2)
		for _, t := range towers {
			if x >= t.x0 && x < t.x1 && y > t.top {
				c = hex(0x120d26)
				wx, wy := (x-t.x0)/(t.x1-t.x0), (y-t.top)*40
				if wx > 0.2 && wx < 0.8 && int(wy)%3 == 1 && int(wx*5)%2 == 1 {
					c = hex(0xffe08a)
				}
			}
		}
		return c
	})
}

func bubbles(w, h int, seed uint64) *image.RGBA {
	r := newRNG(seed)
	type bubble struct {
		x, y, rad float64
		c         rgb
	}
	bs := make([]bubble, 9)
	for i := range bs {
		bs[i] = bubble{r.between(0.1, 0.9), r.between(0.1, 0.9), r.between(0.06, 0.2), mix(hex(0x5ee7ff), hex(0xff5ec4), r.float())}
	}
	bg0, bg1 := hex(0x0d0b2b), hex(0x26215e)
	return paint(w, h, func(x, y float64) rgb {
		c := mix(bg0, bg1, x)
		for _, b := range bs {
			d := math.Hypot((x-b.x)*1.33, y-b.y)
			if d < b.rad {
				c = mix(b.c, hex(0xffffff), (1-d/b.rad)*0.5)
			}
		}
		return c
	})
}

func spiral(w, h int) *image.RGBA {
	core, arm, space := hex(0xfff1c1), hex(0xb18cff), hex(0x05031a)
	return paint(w, h, func(x, y float64) rgb {
		dx, dy := (x-0.5)*1.33, y-0.5
		r := math.Hypot(dx, dy)
		a := math.Atan2(dy, dx)
		v := 0.5 + 0.5*math.Cos(2*a-r*22)
		c := mix(space, arm, v*smooth(0.55, 0.05, r))
		return mix(c, core, smooth(0.12, 0, r))
	})
}

func shards(w, h int, seed uint64) *image.RGBA {
	r := newRNG(seed)
	type line struct{ a, b, c float64 }
	ls := make([]line, 5)
	for i := range ls {
		ang := r.between(0, math.Pi)
		ls[i] = line{math.Cos(ang), math.Sin(ang), -(math.Cos(ang)*r.between(0.2, 0.8) + math.Sin(ang)*r.between(0.2, 0.8))}
	}
	pal := []rgb{hex(0x14213d), hex(0xfca311), hex(0xe5e5e5), hex(0x8338ec), hex(0x3a86ff), hex(0xff006e)}
	return paint(w, h, func(x, y float64) rgb {
		k := 0
		for i, l := range ls {
			if l.a*x+l.b*y+l.c > 0 {
				k |= 1 << i
			}
		}
		return pal[k%len(pal)].scale(0.85 + 0.15*y)
	})
}

func stripes(w, h int) *image.RGBA {
	pal := []rgb{hex(0xff4e50), hex(0xfc913a), hex(0xf9d423), hex(0x5b2a86)}
	return paint(w, h, func(x, y float64) rgb {
		t := x*0.6 + y
		i := int(t*5) % len(pal)
		return pal[i].scale(0.7 + 0.3*(1-y))
	})
}

func moons(w, h int) *image.RGBA {
	night, glow := hex(0x0a0820), hex(0xf4efe1)
	return paint(w, h, func(x, y float64) rgb {
		c := mix(night, hex(0x1b1640), y)
		for i := range 4 {
			cx := 0.14 + float64(i)*0.24
			d := math.Hypot((x-cx)*1.33, y-0.5)
			if d < 0.1 {
				shadow := math.Hypot((x-cx-0.05*float64(i-1))*1.33, y-0.5)
				if shadow > 0.1 || i == 1 {
					c = glow
				} else {
					c = hex(0x2a2550)
				}
			}
		}
		return c
	})
}
