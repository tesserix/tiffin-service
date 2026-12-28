package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const receiptLimit = 4 << 20

// Decode and re-encode to discard embedded metadata and non-image payloads.
func receiptImage(c *gin.Context) []byte {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, receiptLimit+4096)
	f, _, err := c.Request.FormFile("file")
	if err != nil {
		return nil
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8000000/cfg.Height {
		return nil
	}
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil || size > receiptLimit {
		return nil
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}) != nil || buf.Len() > receiptLimit {
		return nil
	}
	return buf.Bytes()
}

func (s *Server) uploadProof(c *gin.Context) {
	if s.Photos == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	data := receiptImage(c)
	if data == nil {
		c.JSON(400, gin.H{"error": "Choose a cropped PNG or JPEG up to 4 MB and 8 megapixels."})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	if err := s.Orders.AttachProof(ctx, claims(c).Sub, c.Param("id"), data, s.Photos); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) viewProof(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	if s.Photos == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	ctx := c.Request.Context()
	key, err := s.Orders.ProofKey(ctx, c.Param("id"))
	if err != nil {
		s.fail(c, err)
		return
	}
	body, _, err := s.Photos.Get(ctx, key)
	if err != nil {
		s.fail(c, err)
		return
	}
	defer body.Close()
	c.DataFromReader(http.StatusOK, -1, "image/jpeg", body, nil)
}
