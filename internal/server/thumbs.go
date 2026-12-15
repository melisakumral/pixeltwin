package server

import (
	"image/color"
	"sync"

	"github.com/melisakumral/pixeltwin/internal/analysis"
	"github.com/melisakumral/pixeltwin/internal/imageio"
)

// ThumbSize is the longest side of a thumbnail in pixels: enough for the
// largest tile on a high-density screen.
const ThumbSize = 256

// thumbBackground fills transparent areas, matching the dashboard's night sky.
var thumbBackground = color.RGBA{R: 0x1a, G: 0x14, B: 0x40, A: 0xff}

// thumbCache keeps rendered thumbnails in memory and limits how many are
// rendered at once. When it is full it starts over; thumbnails are cheap
// to rebuild and the dashboard asks for the same few again and again.
type thumbCache struct {
	mu    sync.Mutex
	limit int
	data  map[string][]byte
	slots chan struct{}
}

func newThumbCache(limit, parallel int) *thumbCache {
	return &thumbCache{limit: limit, data: map[string][]byte{}, slots: make(chan struct{}, max(1, parallel))}
}

func (c *thumbCache) get(key string, render func() ([]byte, error)) ([]byte, error) {
	c.mu.Lock()
	b, ok := c.data[key]
	c.mu.Unlock()
	if ok {
		return b, nil
	}
	c.slots <- struct{}{}
	b, err := render()
	<-c.slots
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if len(c.data) >= c.limit {
		c.data = map[string][]byte{}
	}
	c.data[key] = b
	c.mu.Unlock()
	return b, nil
}

func (c *thumbCache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.data)
}

// renderThumb decodes an image file and renders its JPEG thumbnail. Only
// the server reads the original; the browser only ever sees thumbnails.
func renderThumb(path string, maxPixels int) ([]byte, error) {
	img, _, err := imageio.Decode(path, maxPixels)
	if err != nil {
		return nil, err
	}
	return imageio.ThumbnailJPEG(img, ThumbSize, 82, thumbBackground)
}

func imageInfo(im analysis.Image) imageio.Info {
	return imageio.Info{Format: im.Format, Width: im.Width, Height: im.Height, Bytes: im.Bytes}
}
