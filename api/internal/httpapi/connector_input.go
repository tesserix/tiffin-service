package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func singleValues(values url.Values) bool {
	for _, entries := range values {
		if len(entries) != 1 {
			return false
		}
	}
	return true
}

func connectorBody(c *gin.Context, media string, limit int64) ([]byte, bool) {
	kind, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || kind != media || len(c.Request.Header.Values("Content-Type")) != 1 || c.GetHeader("Content-Encoding") != "" {
		c.AbortWithStatus(http.StatusUnsupportedMediaType)
		return nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	if err != nil {
		c.AbortWithStatus(http.StatusRequestEntityTooLarge)
		return nil, false
	}
	return body, true
}

func connectorJSON(c *gin.Context, dst any, limit int64) bool {
	body, ok := connectorBody(c, "application/json", limit)
	if !ok {
		return false
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' || !utf8.Valid(body) || !json.Valid(body) ||
		!uniqueFields(json.NewDecoder(bytes.NewReader(body)), 0) || json.Unmarshal(body, dst) != nil {
		c.AbortWithStatusJSON(400, gin.H{"error": "invalid_request"})
		return false
	}
	return true
}

// encoding/json otherwise merges repeated keys and matches struct fields without regard to case.
func uniqueFields(d *json.Decoder, depth int) bool {
	if depth > 16 {
		return false
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return true
	}
	keys := make(map[string]bool)
	for d.More() {
		if token == json.Delim('{') {
			name, err := d.Token()
			key, ok := name.(string)
			key = strings.ToLower(key)
			if err != nil || !ok || keys[key] {
				return false
			}
			keys[key] = true
		}
		if !uniqueFields(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}
