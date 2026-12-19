package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"

	"github.com/skip2/go-qrcode"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// QRImage is a rendered QR code. Public-key QRs are ordinary data; secret
// QRs (paper backup) are rendered here so the secret never becomes a JS
// string — the frontend only shows the image once and drops it.
type QRImage struct {
	DataURL string `json:"dataUrl"`
	// Modules is the QR size in modules without the quiet zone (version 40 = 177).
	Modules int `json:"modules"`
	// Version is the QR version (1–40).
	Version int `json:"version"`
	// Level is the error correction level ("L", "M", "Q", "H").
	Level string `json:"level"`
	// Dense is true for codes above version 25 (≈ 117 modules), where
	// phone scanning gets unreliable: the UI shows the "use Save as .txt"
	// fallback note prominently (OQ-05).
	Dense bool `json:"dense"`
}

var levelNames = map[qrcode.RecoveryLevel]string{
	qrcode.Low: "L", qrcode.Medium: "M", qrcode.High: "Q", qrcode.Highest: "H",
}

// renderQR encodes text at the given level (OQ-05: M for public keys) as a
// PNG data URL with a 4-module quiet zone and px pixels per module.
func renderQR(text string, level qrcode.RecoveryLevel, px int) (QRImage, error) {
	img, q, err := qrImage(text, level, px)
	if err != nil {
		return QRImage{}, err
	}
	url, err := pngDataURL(img)
	if err != nil {
		return QRImage{}, err
	}
	modules := img.Bounds().Dx()/px - 8
	return QRImage{
		DataURL: url, Modules: modules, Version: q.VersionNumber,
		Level: levelNames[level], Dense: q.VersionNumber > 25,
	}, nil
}

// qrImage draws the QR code of text (4-module quiet zone, px per module).
func qrImage(text string, level qrcode.RecoveryLevel, px int) (*image.Gray, *qrcode.QRCode, error) {
	q, err := qrcode.New(text, level)
	if err != nil {
		return nil, nil, err
	}
	bm := q.Bitmap() // includes the 4-module border
	n := len(bm)
	img := image.NewGray(image.Rect(0, 0, n*px, n*px))
	for y, row := range bm {
		for x, black := range row {
			c := color.Gray{0xFF}
			if black {
				c = color.Gray{0}
			}
			draw.Draw(img, image.Rect(x*px, y*px, (x+1)*px, (y+1)*px), &image.Uniform{c}, image.Point{}, draw.Src)
		}
	}
	return img, q, nil
}

func pngDataURL(img image.Image) (string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

var (
	monoOnce sync.Once
	monoFont *opentype.Font
	monoErr  error
)

// renderText draws lines in Go Mono (black on white) for secret text that
// must be shown but not handed to JS as a string (paper backup, Reveal).
// size is the font size in px; the image is rendered at 2× for print.
func renderText(lines []string, size float64) (string, error) {
	monoOnce.Do(func() { monoFont, monoErr = opentype.Parse(gomono.TTF) })
	if monoErr != nil {
		return "", monoErr
	}
	const scale = 2
	face, err := opentype.NewFace(monoFont, &opentype.FaceOptions{Size: size * scale, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return "", err
	}
	defer face.Close()
	m := face.Metrics()
	lineH := (m.Height * 13 / 10).Ceil()
	pad := int(size * scale / 2)
	w := 0
	for _, l := range lines {
		if a := font.MeasureString(face, l).Ceil(); a > w {
			w = a
		}
	}
	img := image.NewGray(image.Rect(0, 0, w+2*pad, lineH*len(lines)+2*pad))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	d := &font.Drawer{Dst: img, Src: image.Black, Face: face}
	for i, l := range lines {
		d.Dot = fixed.P(pad, pad+i*lineH+m.Ascent.Ceil())
		d.DrawString(l)
	}
	return pngDataURL(img)
}
