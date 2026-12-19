package app

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"  // QR photo formats
	_ "image/jpeg" // QR photo formats
	"image/png"

	"github.com/makiuchi-d/gozxing"
	gzqr "github.com/makiuchi-d/gozxing/qrcode"
	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/skip2/go-qrcode"
	_ "golang.org/x/image/webp" // QR photo formats
)

// Limits for "open a photo of the QR code" (paper backup import, OQ-33).
const (
	// MaxQRImageBytes bounds the image file size.
	MaxQRImageBytes = 32 << 20
	// MaxQRImagePixels bounds width × height before decoding (decompression bombs).
	MaxQRImagePixels = 50_000_000
	// RevealSeconds is how long Reveal shows a secret key (OQ-27).
	RevealSeconds = 30
)

var (
	errQRUnreadable = errors.New("no readable QR code found in the image")
	errNotImage     = errors.New("the file isn't a PNG, JPEG, GIF or WebP image")
)

// SavePublicQR writes the public key's QR code (level M, OQ-05) to path as
// a PNG ("Save as image" in the QR dialog). Not secret.
func (s *KeysService) SavePublicQR(id, path string, overwrite bool) error {
	info, err := s.info(id)
	if err != nil {
		return wrap(err)
	}
	if info.Public == "" {
		return wrap(keys.ErrNoPublicKey)
	}
	img, _, err := qrImage(info.Public, qrcode.Medium, 6)
	if err != nil {
		return wrap(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return wrap(err)
	}
	return wrap(secure.WriteFileAtomic(path, buf.Bytes(), false, overwrite))
}

// Reveal is the secret key rendered as an image for RevealSeconds
// (Advanced → key details, OQ-27). There is deliberately no text form and no
// copy: the frontend shows the image, then drops it.
type Reveal struct {
	KeyImage string `json:"keyImage"`
	Seconds  int    `json:"seconds"`
	// Length is the number of characters, for the image's alt text (OQ-48).
	Length int `json:"length"`
	// CaptureBlocked is true only where AgeDesk could exclude the window
	// from screen capture (not implemented yet: always false, M5).
	CaptureBlocked bool `json:"captureBlocked"`
}

// Reveal renders a native key's secret for display. Advanced mode only,
// and it needs the vault passphrase (OQ-27, OQ-28).
func (s *KeysService) Reveal(id, vaultPass string) (Reveal, error) {
	if s.a.settings.get().Mode != "advanced" {
		return Reveal{}, wrap(errAdvancedOnly)
	}
	if err := s.verifyVault(vaultPass); err != nil {
		return Reveal{}, wrap(err)
	}
	var out Reveal
	err := s.withKeys([]string{id}, func(ks []*keys.Key) error {
		k := ks[0]
		if k.Type != keys.TypePQ && k.Type != keys.TypeX25519 {
			return keys.ErrSOPSUnsupported // one-line native keys only
		}
		img, err := renderText([]string{string(k.Secret)}, 13)
		if err != nil {
			return err
		}
		out = Reveal{KeyImage: img, Seconds: RevealSeconds, Length: len(k.Secret)}
		return nil
	})
	return out, wrap(err)
}

// ImportQRImage imports a paper-backup key from a photo or scan of its QR
// code (OQ-33: image file instead of a live camera). The image is decoded
// in Go; the key text never reaches the frontend.
func (s *KeysService) ImportQRImage(path string, opt ImportOptions) (ImportResult, error) {
	text, err := decodeQRFile(path)
	if err != nil {
		return ImportResult{}, wrap(err)
	}
	defer secure.Zero(text)
	return s.importData(text, opt)
}

// decodeQRFile returns the text of the first QR code in the image at path.
// The caller zeroes the result.
func decodeQRFile(path string) ([]byte, error) {
	data, err := readLimited(path, MaxQRImageBytes)
	if errors.Is(err, keys.ErrTooLarge) {
		return nil, errNotImage
	}
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errNotImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > MaxQRImagePixels {
		return nil, errNotImage
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errNotImage
	}
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, errQRUnreadable
	}
	// Photos need the finder-pattern detector; clean images (a saved QR
	// or a flat scan) decode more reliably in pure-barcode mode, which the
	// detector sometimes misreads on large versions.
	for _, h := range []gozxing.DecodeHintType{gozxing.DecodeHintType_TRY_HARDER, gozxing.DecodeHintType_PURE_BARCODE} {
		res, err := gzqr.NewQRCodeReader().Decode(bmp, map[gozxing.DecodeHintType]interface{}{h: true})
		if err == nil {
			return []byte(res.GetText()), nil
		}
	}
	return nil, errQRUnreadable
}
