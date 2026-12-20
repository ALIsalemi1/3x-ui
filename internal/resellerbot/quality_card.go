package resellerbot

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"
)

// See assets/radar/build.cjs for the layout and pre-shaped Persian labels.
//
//go:embed assets/radar/fa.png
var radarFA []byte

//go:embed assets/radar/en.png
var radarEN []byte

//go:embed assets/radar/digits.png
var radarDigits []byte

type radarCard struct {
	*image.RGBA
	digits  image.Image
	english bool
}

var (
	radarGreen = color.RGBA{83, 231, 194, 255}
	radarRed   = color.RGBA{255, 119, 131, 255}
	radarGold  = color.RGBA{255, 198, 108, 255}
	radarGray  = color.RGBA{117, 141, 165, 255}
	radarEmpty = color.RGBA{70, 93, 117, 255}
)

func (c radarCard) x(n int) int {
	if c.english {
		return n
	}
	return c.Bounds().Dx() - n
}

// Composite centered, left-to-right measurements, independent of chat direction.
func (c radarCard) metric(x, y int, s string, ms bool) {
	const glyphs = "0123456789.:%–"
	step := func(ch rune) int {
		switch ch {
		case '.', ':':
			return 12
		case '%':
			return 36
		}
		return 23
	}
	width := 0
	for _, ch := range s {
		width += step(ch)
	}
	if ms {
		width += 55
	}
	cursor := c.x(x) - width/2
	for _, ch := range s {
		i := strings.IndexRune(glyphs, ch)
		left := cursor + step(ch)/2 - 24
		draw.Draw(c.RGBA, image.Rect(left, y-32, left+48, y+32), c.digits, image.Pt(48*i, 0), draw.Over)
		cursor += step(ch)
	}
	if ms {
		draw.Draw(c.RGBA, image.Rect(cursor, y-30, cursor+56, y+34), c.digits, image.Pt(686, 0), draw.Over)
	}
}

func (c radarCard) route(y int, row radarRow) {
	status := radarEmpty
	latency, availability := "–", "–"
	switch row.State {
	case "ok":
		status = radarGreen
		if row.MS != nil && *row.MS >= 0 && *row.MS < 100000 {
			latency = fmt.Sprintf("%.0f", *row.MS)
		}
	case "fail":
		status = radarRed
	case "disabled":
		status = radarGray
	}
	if row.State == "ok" || row.State == "fail" {
		if pct, ok := row.uptime(); ok {
			availability = fmt.Sprintf("%.2f%%", pct)
			availability = strings.Replace(availability, ".00%", "%", 1)
		}
	}
	c.metric(416, y, latency, latency != "–")
	c.metric(642, y, availability, false)
	for i := -11; i <= 11; i++ {
		for j := -11; j <= 11; j++ {
			if d := i*i + j*j; d <= 121 && (status != radarGray || d >= 49) {
				c.SetRGBA(c.x(71)+i, y+j, status)
			}
		}
	}
	// Earliest on the left. Each bar combines two one-minute samples.
	for i := 0; i < 30; i++ {
		passed, total := 0., 0.
		for j := 0; j < 2; j++ {
			k := len(row.Minutes) - 60 + 2*i + j
			if k >= 0 {
				p, n := radarCounts(row.Minutes[k])
				passed += p
				total += n
			}
		}
		shade := radarEmpty
		switch {
		case total == 0:
		case passed == total:
			shade = radarGreen
		case passed == 0:
			shade = radarRed
		default:
			shade = radarGold
		}
		left := c.x(888) - 134 + i*9
		draw.Draw(c.RGBA, image.Rect(left, y-14, left+7, y+14), image.NewUniform(shade), image.Point{}, draw.Src)
	}
}

func (r radarReport) renderCard(lang string) []byte {
	template := radarFA
	if lang == langEN {
		template = radarEN
	}
	bg, err := png.Decode(bytes.NewReader(template))
	if err != nil {
		return nil
	}
	digits, err := png.Decode(bytes.NewReader(radarDigits))
	if err != nil {
		return nil
	}
	c := radarCard{image.NewRGBA(bg.Bounds()), digits, lang == langEN}
	draw.Draw(c.RGBA, bg.Bounds(), bg, image.Point{}, draw.Src)
	c.metric(505, 208, r.clock(), false)
	y := 400
	for i, route := range radarRoutes {
		if i > 0 && route.country != radarRoutes[i-1].country {
			y += 112
		}
		c.route(y, r.Rows[route.id])
		y += 72
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&buf, c.RGBA) != nil {
		return nil
	}
	return buf.Bytes()
}

// Bound memory to two images, even for long-running bots.
type radarImageCache struct {
	mu   sync.Mutex
	ts   int64
	data []byte
}

var radarImages [2]radarImageCache

func (r radarReport) card(lang string) []byte {
	cache := &radarImages[0]
	if lang == langEN {
		cache = &radarImages[1]
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.ts != r.TS || cache.data == nil {
		cache.data = r.renderCard(lang)
		cache.ts = r.TS
	}
	return cache.data
}
