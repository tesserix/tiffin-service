package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/auth"
)

func TestSeparateMobileTransport(t *testing.T) {
	signer, err := auth.NewSigner(strings.Repeat("x", 32), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	server := Server{Deps{Signer: signer, CognitoID: "test"}}
	router := gin.New()
	router.GET("/api/v1/me", server.authn(), func(c *gin.Context) { c.Status(http.StatusOK) })
	web, _ := signer.Issue("id", "user@example.test", time.Minute)
	app, _ := signer.IssueMobile("id", "user@example.test", "")
	for _, tc := range []struct {
		header, cookie string
		want           int
	}{
		{web, "", 401},
		{"", app, 401},
		{"", web, 200},
		{app, "", 200},
		{"invalid", web, 401},
	} {
		r := httptest.NewRequest("GET", "/api/v1/me", nil)
		r.Header.Set("X-Mothersden", "1")
		r.Header.Set("X-Portal", customerHost)
		r.Header.Set("X-MD-Mobile", tc.header)
		r.AddCookie(&http.Cookie{Name: sessionKey, Value: tc.cookie})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("transport binding returned %d, want %d", w.Code, tc.want)
		}
	}
}
