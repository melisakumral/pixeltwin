package synth

import (
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"github.com/melisakumral/pixeltwin/internal/imageio"
)

// BaseWidth and BaseHeight are the size of every original in the demo set.
const (
	BaseWidth  = 640
	BaseHeight = 480
)

// Variant turns an original into one of the copies that pile up on a
// phone or laptop: a smaller export, a recompressed JPEG, a crop, a GIF.
type Variant struct {
	Name   string // short label, e.g. "half"
	Dir    string // folder of the demo set it is written to
	Suffix string // file name suffix including the extension
	Make   func(src *image.RGBA) image.Image
	Encode func(img image.Image) ([]byte, error)
}

func encodePNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

func encodeJPEG(q int) func(image.Image) ([]byte, error) {
	return func(img image.Image) ([]byte, error) {
		var b bytes.Buffer
		err := jpeg.Encode(&b, img, &jpeg.Options{Quality: q})
		return b.Bytes(), err
	}
}

func encodeGIF(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := gif.Encode(&b, img, &gif.Options{NumColors: 256})
	return b.Bytes(), err
}

func same(src *image.RGBA) image.Image { return src }

func scaled(k float64) func(*image.RGBA) image.Image {
	return func(src *image.RGBA) image.Image {
		b := src.Bounds()
		return imageio.Resize(src, int(float64(b.Dx())*k), int(float64(b.Dy())*k))
	}
}

// Crop removes frac of the width and height from every side.
func Crop(src *image.RGBA, frac float64) *image.RGBA {
	b := src.Bounds()
	dx, dy := int(float64(b.Dx())*frac), int(float64(b.Dy())*frac)
	r := image.Rect(b.Min.X+dx, b.Min.Y+dy, b.Max.X-dx, b.Max.Y-dy)
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := range r.Dy() {
		copy(out.Pix[y*out.Stride:], src.Pix[src.PixOffset(r.Min.X, r.Min.Y+y):src.PixOffset(r.Max.X, r.Min.Y+y)])
	}
	return out
}

// Variants lists every kind of copy, the original first.
func Variants() []Variant {
	return []Variant{
		{"original", "camera", ".png", same, encodePNG},
		{"half", "phone", "_web.jpg", scaled(0.5), encodeJPEG(82)},
		{"q25", "phone", "_q25.jpg", same, encodeJPEG(25)},
		{"crop", "edits", "_crop.png", func(s *image.RGBA) image.Image { return Crop(s, 0.03) }, encodePNG},
		{"gif", "chat", ".gif", same, encodeGIF},
		{"tiny", "chat", "_tiny.jpg", scaled(0.25), encodeJPEG(70)},
	}
}

// demoPlan maps each scene to the variants it gets; scenes not listed are
// written as single originals with no copies.
var demoPlan = map[string][]string{
	"aurora-veil":    {"original", "half", "q25", "crop", "gif"},
	"desert-dunes":   {"original", "half", "tiny"},
	"orbit-checker":  {"original", "gif"},
	"tidal-rings":    {"original", "half", "q25", "tiny"},
	"alpine-ridge":   {"original", "crop", "half"},
	"mosaic-tiles":   {"original", "q25"},
	"plasma-bloom":   {"original", "half", "gif", "tiny"},
	"neon-skyline":   {"original", "crop", "q25", "half", "tiny", "gif"},
	"bubble-field":   {"original", "half"},
	"spiral-galaxy":  {"original", "q25", "crop"},
	"sunset-stripes": {"original", "tiny"},
}

// File is one image of the demo set.
type File struct {
	Path    string // slash-separated, relative to the demo root
	Scene   string
	Variant string
}

// Plan lists the demo set without writing it.
func Plan() []File {
	vs := map[string]Variant{}
	for _, v := range Variants() {
		vs[v.Name] = v
	}
	var out []File
	for _, s := range Scenes() {
		names, ok := demoPlan[s.Name]
		if !ok {
			names = []string{"original"}
		}
		for _, n := range names {
			v := vs[n]
			out = append(out, File{Path: v.Dir + "/" + s.Name + v.Suffix, Scene: s.Name, Variant: n})
		}
	}
	return out
}

// Render draws one demo file and returns its encoded bytes.
func Render(f File) ([]byte, error) {
	var scene *Scene
	for _, s := range Scenes() {
		if s.Name == f.Scene {
			scene = &s
			break
		}
	}
	if scene == nil {
		return nil, fmt.Errorf("unknown scene %q", f.Scene)
	}
	for _, v := range Variants() {
		if v.Name == f.Variant {
			return v.Encode(v.Make(scene.Draw(BaseWidth, BaseHeight)))
		}
	}
	return nil, fmt.Errorf("unknown variant %q", f.Variant)
}

// WriteDemo writes the whole demo set under dir and returns its files.
func WriteDemo(dir string) ([]File, error) {
	plan := Plan()
	originals := map[string]*image.RGBA{}
	vs := map[string]Variant{}
	for _, v := range Variants() {
		vs[v.Name] = v
	}
	for _, s := range Scenes() {
		originals[s.Name] = s.Draw(BaseWidth, BaseHeight)
	}
	for _, f := range plan {
		v := vs[f.Variant]
		data, err := v.Encode(v.Make(originals[f.Scene]))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Path, err)
		}
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return nil, err
		}
	}
	return plan, nil
}
