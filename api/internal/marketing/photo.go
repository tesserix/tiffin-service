package marketing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"regexp"
	"strings"
)

type PhotoStore interface {
	Put(context.Context, string, string, io.Reader) error
	Get(context.Context, string) (io.ReadCloser, string, error)
}

var privateKey = regexp.MustCompile(`^private:[0-9a-f]{64}$`)

const MaxPhoto = 4 << 20

func objectName(key string) string {
	return "private/marketing/" + strings.TrimPrefix(key, "private:") + ".jpg"
}

// Decode before storage to remove metadata, trailing data and untrusted file names.
func (c Config) StorePhoto(ctx context.Context, raw []byte) (string, error) {
	if c.Photos == nil || len(raw) > MaxPhoto {
		return "", ErrInput
	}
	img, err := decodePhoto(raw)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}) != nil || buf.Len() > 3<<20 {
		return "", ErrInput
	}
	key := fmt.Sprintf("private:%x", sha256.Sum256(buf.Bytes()))
	if err := c.Photos.Put(ctx, objectName(key), "image/jpeg", &buf); err != nil {
		return "", ErrOffline
	}
	return key, nil
}

func (c Config) privatePhoto(ctx context.Context, key string) ([]byte, string, error) {
	if c.Photos == nil || !privateKey.MatchString(key) {
		return nil, "", ErrInput
	}
	r, _, err := c.Photos.Get(ctx, objectName(key))
	if err != nil {
		return nil, "", ErrOffline
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, (3<<20)+1))
	if err != nil || len(data) > 3<<20 || fmt.Sprintf("private:%x", sha256.Sum256(data)) != key {
		return nil, "", ErrConflict
	}
	return data, "image/jpeg", nil
}

func decodePhoto(raw []byte) (image.Image, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (kind != "png" && kind != "jpeg") || cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 12000000 {
		return nil, ErrInput
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, ErrInput
	}
	return img, nil
}
