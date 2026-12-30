package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/marketing"
)

func (s *Server) campaignPhoto(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if c.GetHeader("X-MD-Mobile") != "" {
		c.AbortWithStatus(403)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, marketing.MaxPhoto))
	if err != nil {
		c.AbortWithStatus(413)
		return
	}
	key, err := s.Marketing.StorePhoto(c.Request.Context(), raw)
	if err != nil {
		c.JSON(400, gin.H{"error": "Choose a PNG or JPEG up to 4 MB and 12 megapixels."})
		return
	}
	c.JSON(200, gin.H{"key": key})
}

func (s *Server) exportPhoto(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if c.GetHeader("X-MD-Mobile") != "" {
		c.AbortWithStatus(403)
		return
	}
	var in struct {
		ID       string
		Revision int
	}
	if !connectorJSON(c, &in, 512) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 22*time.Second)
	defer cancel()
	svc, err := s.Marketing.Configured(ctx, s.Secrets, "drive")
	if err == nil {
		err = svc.ExportApproved(ctx, marketingActor(c), in.ID, in.Revision)
	}
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Status(204)
}

func validDraftDownload(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Fragment == "" &&
		(u.Host == "files.oaiusercontent.com" || u.Host == "file-service.openai.com" ||
			(u.Host == "chatgpt.com" && strings.HasPrefix(u.Path, "/backend-api/estuary/content")))
}

func (s *Server) importDraftPhoto(ctx context.Context, raw string) (string, error) {
	if !validDraftDownload(raw) {
		return "", marketing.ErrInput
	}
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", marketing.ErrInput
	}
	res, err := client.Do(req)
	if err != nil {
		return "", marketing.ErrOffline
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > marketing.MaxPhoto {
		return "", marketing.ErrInput
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, marketing.MaxPhoto+1))
	if err != nil {
		return "", marketing.ErrOffline
	}
	return s.Marketing.StorePhoto(ctx, data)
}
