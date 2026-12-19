package crypt

import (
	"bytes"
	"context"
	"io"
	"os"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// MaxTextSize bounds in-memory text decryption (plaintext bytes).
const MaxTextSize = 16 << 20

// EncryptText encrypts a message in memory and returns ASCII-armored output
// (armor is always on for text).
func EncryptText(plaintext []byte, recipients []age.Recipient, opts Options) (string, error) {
	if len(plaintext) > MaxTextSize {
		return "", ErrTooLarge
	}
	opts.Armor = true
	var buf bytes.Buffer
	if _, err := Encrypt(context.Background(), &buf, bytes.NewReader(plaintext), recipients, opts); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// DecryptText decrypts an armored (or binary) message in memory. The whole
// message is authenticated before anything is returned; on error any partial
// plaintext is zeroed. The caller should secure.Zero the result when done.
func DecryptText(ciphertext []byte, identities []age.Identity, opts DecryptOptions) ([]byte, *DecryptResult, error) {
	r, res, err := NewDecryptReader(context.Background(), bytes.NewReader(ciphertext), identities, opts)
	if err != nil {
		return nil, res, err
	}
	buf := make([]byte, 0, min(len(ciphertext), MaxTextSize))
	out := bytes.NewBuffer(buf)
	n, err := io.Copy(out, io.LimitReader(r, MaxTextSize+1))
	if err == nil && n > MaxTextSize {
		err = ErrTooLarge
	}
	if err != nil {
		secure.Zero(out.Bytes())
		return nil, res, err
	}
	res.Written = n
	return out.Bytes(), res, nil
}

// NewReaderAt opens an age file for random access via age.DecryptReaderAt
// (used for previews and listing zip archives without decrypting everything).
// Armored files are refused (ErrArmoredNotSeekable). The final chunk is
// authenticated up front; every ReadAt only returns authenticated data.
func NewReaderAt(ctx context.Context, src io.ReaderAt, size int64, identities []age.Identity, opts DecryptOptions) (io.ReaderAt, int64, *DecryptResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	prefix := make([]byte, min(size, maxArmorWhitespace+64))
	n, _ := src.ReadAt(prefix, 0)
	if IsArmored(prefix[:n]) {
		return nil, 0, nil, ErrArmoredNotSeekable
	}
	h, _, err := ReadHeader(io.NewSectionReader(src, 0, size))
	if err != nil {
		return nil, 0, nil, err
	}
	res := &DecryptResult{Header: h, Matched: -1}
	key, idx, err := selectFileKey(ctx, h, identities, opts)
	if err != nil {
		return nil, 0, res, err
	}
	res.Matched = idx
	ra, ptSize, err := age.DecryptReaderAt(src, size, age.NewInjectedFileKeyIdentity(key))
	secure.Zero(key)
	if err != nil {
		return nil, 0, res, err
	}
	res.Written = ptSize
	return ra, ptSize, res, nil
}

// SeekableFile is a decrypted, random-access view of an age file on disk.
type SeekableFile struct {
	*io.SectionReader
	Result *DecryptResult
	f      *os.File
}

// Close closes the underlying file.
func (s *SeekableFile) Close() error { return s.f.Close() }

// OpenSeekable opens path for random-access decryption (binary age files only).
func OpenSeekable(ctx context.Context, path string, identities []age.Identity, opts DecryptOptions) (*SeekableFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	ra, n, res, err := NewReaderAt(ctx, f, fi.Size(), identities, opts)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &SeekableFile{SectionReader: io.NewSectionReader(ra, 0, n), Result: res, f: f}, nil
}
