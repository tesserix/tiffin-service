package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/db"
)

const mobileCallback = "app.tesserix.tiffin://callback"

func allowMobileLogin(c *gin.Context) bool {
	c.Header("Cache-Control", "private, no-store")
	if !samePortal(c) || portal(c) != customerHost {
		c.AbortWithStatus(http.StatusForbidden)
		return false
	}
	return true
}

// The app retains the verifier in memory while only the challenge goes to the browser.
func (s *Server) mobileStart(c *gin.Context) {
	if !allowMobileLogin(c) {
		return
	}
	state, verifier := rand.Text(), rand.Text()+rand.Text()
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {s.CognitoID},
		"response_type":         {"code"},
		"identity_provider":     {"MothersDenGoogle"},
		"prompt":                {"select_account"},
		"redirect_uri":          {mobileCallback},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"code_challenge_method": {"S256"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
	}
	c.JSON(http.StatusOK, gin.H{"url": cognitoURL + "/oauth2/authorize?" + q.Encode(), "state": state, "verifier": verifier})
}

func (s *Server) mobileExchange(c *gin.Context) {
	if !allowMobileLogin(c) {
		return
	}
	var input struct {
		Code     string `json:"code" binding:"required,max=2048"`
		Verifier string `json:"verifier" binding:"min=43,max=128"`
		Referral string `json:"referral_code"`
	}
	if !bind(c, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	p, err := s.exchange(ctx, mobileCallback, input.Code, input.Verifier)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Google sign-in failed. Try again."})
		return
	}
	u, err := s.Customers.SignIn(db.VerifiedLogin(ctx, p.Email), p.Email, p.Name, input.Referral)
	if err != nil {
		s.fail(c, err)
		return
	}
	token, err := s.Signer.IssueMobile(u.ID, u.Email, p.Picture)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token})
}
