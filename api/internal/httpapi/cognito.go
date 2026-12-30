package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/db"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
)

const (
	customerHost = "mothersden.fe3dr.com"
	vendorHost   = "admin-mothersden.fe3dr.com"
	cognitoURL   = "https://login.fe3dr.com"
	flowCookie   = "__Host-md-flow"
	sessionKey   = "__Host-md-session"
	inviteCookie = "__Host-md-invite"
)

func portal(c *gin.Context) string {
	switch host := c.GetHeader("X-Portal"); host {
	case customerHost, vendorHost:
		return host
	}
	return ""
}

func samePortal(c *gin.Context) bool {
	host := portal(c)
	return host != "" && c.GetHeader("X-Mothersden") == "1" &&
		(c.Request.Method == http.MethodGet || c.GetHeader("Origin") == "https://"+host)
}

func cookie(c *gin.Context, name, value string, seconds int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: seconds,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func destination(host, next string) string {
	if host == vendorHost {
		return "/admin"
	}
	switch next {
	case "/address", "/checkout", "/chat", "/orders", "/rewards", "/meal-updates":
		return next
	}
	if date, ok := strings.CutPrefix(next, "/chat?date="); ok {
		if _, err := time.Parse(time.DateOnly, date); err == nil {
			return next
		}
	}
	return "/"
}

func (s *Server) switchAccount(c *gin.Context) {
	if !samePortal(c) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	c.Header("Cache-Control", "no-store")
	if code := strings.ToUpper(strings.TrimSpace(c.Query("ref"))); portal(c) == customerHost && code != "" {
		if !loyalty.ValidID(code) {
			s.fail(c, customers.ErrReferral)
			return
		}
		cookie(c, inviteCookie, code, 120)
	}
	cookie(c, sessionKey, "", -1)
	q := url.Values{
		"client_id":  {s.CognitoID},
		"logout_uri": {"https://" + portal(c) + "/api/v1/auth/google"},
	}
	c.JSON(http.StatusOK, gin.H{"url": cognitoURL + "/logout?" + q.Encode()})
}

// Cognito Classic drops prompt on the built-in Google provider. The dedicated
// OIDC provider routes only its outbound authorization request here. Google
// sends codes directly to Cognito, which still verifies the identity.
func (s *Server) chooseGoogle(c *gin.Context) {
	const callback = cognitoURL + "/oauth2/idpresponse"
	if portal(c) != customerHost || s.GoogleID == "" || c.Query("client_id") != s.GoogleID ||
		c.Query("redirect_uri") != callback || c.Query("response_type") != "code" || c.Query("state") == "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	q := url.Values{
		"client_id":     {s.GoogleID},
		"response_type": {"code"},
		"redirect_uri":  {callback},
		"scope":         {"openid email profile"},
		"prompt":        {"select_account"},
		"state":         {c.Query("state")},
	}
	for _, key := range []string{"nonce", "code_challenge", "code_challenge_method"} {
		if value := c.Query(key); value != "" {
			q.Set(key, value)
		}
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Redirect(http.StatusFound, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode())
}

func (s *Server) google(c *gin.Context) {
	host := portal(c)
	if host == "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	state, verifier := rand.Text(), rand.Text()+rand.Text()
	challenge := sha256.Sum256([]byte(verifier))
	provider := "Google"
	if s.GoogleID != "" {
		provider = "MothersDenGoogle"
	}
	flow := state + "." + verifier + "." + destination(host, c.Query("next"))
	code := strings.ToUpper(strings.TrimSpace(c.Query("ref")))
	if pending, err := c.Cookie(inviteCookie); err == nil {
		cookie(c, inviteCookie, "", -1)
		if !c.Request.URL.Query().Has("ref") {
			code = pending
		}
	}
	if host == customerHost && code != "" {
		if !loyalty.ValidID(code) {
			c.Redirect(http.StatusSeeOther, "/login?error=referral")
			return
		}
		flow += "." + code
	}
	cookie(c, flowCookie, flow, 600)
	q := url.Values{
		"client_id":             {s.CognitoID},
		"response_type":         {"code"},
		"identity_provider":     {provider},
		"prompt":                {"select_account"},
		"redirect_uri":          {"https://" + host + "/api/v1/auth/callback"},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"code_challenge_method": {"S256"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, cognitoURL+"/oauth2/authorize?"+q.Encode())
}

type profile struct {
	Sub      string          `json:"sub"`
	Email    string          `json:"email"`
	Verified json.RawMessage `json:"email_verified"`
	Name     string          `json:"name"`
	Picture  string          `json:"picture"`
}

func verifiedProfile(raw []byte) (profile, error) {
	var p profile
	if json.Unmarshal(raw, &p) != nil || p.Sub == "" || p.Email == "" || (string(p.Verified) != "true" && string(p.Verified) != `"true"`) {
		return profile{}, errors.New("missing verified identity")
	}
	// A missing or untrusted photo must never prevent sign-in.
	if photo, err := url.Parse(p.Picture); len(p.Picture) > 1024 || err != nil || photo.Scheme != "https" ||
		photo.Host != "lh3.googleusercontent.com" || photo.User != nil || !strings.HasPrefix(p.Picture, "https://lh3.googleusercontent.com/") {
		p.Picture = ""
	}
	return p, nil
}

// Only the server exchanges the code. Use the access token directly at
// Cognito's UserInfo endpoint, never accept a browser-supplied profile.
func (s *Server) exchange(ctx context.Context, redirect, code, verifier string) (profile, error) {
	form := url.Values{
		"client_id":     {s.CognitoID},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirect},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cognitoURL+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return profile{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return profile{}, err
	}
	defer resp.Body.Close()
	var token struct {
		Access string `json:"access_token"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&token) != nil || token.Access == "" {
		return profile{}, errors.New("code exchange failed")
	}
	info, err := http.NewRequestWithContext(ctx, http.MethodGet, cognitoURL+"/oauth2/userInfo", nil)
	if err != nil {
		return profile{}, err
	}
	info.Header.Set("Authorization", "Bearer "+token.Access)
	res, err := client.Do(info)
	if err != nil {
		return profile{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65536))
	if err != nil || res.StatusCode != 200 {
		return profile{}, errors.New("profile unavailable")
	}
	return verifiedProfile(raw)
}

func (s *Server) callback(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	host := portal(c)
	raw, err := c.Cookie(flowCookie)
	cookie(c, flowCookie, "", -1)
	flow := strings.Split(raw, ".")
	var referral string
	if len(flow) == 4 && host == customerHost && loyalty.ValidID(flow[3]) {
		referral, flow = flow[3], flow[:3]
	}
	fail := func() { c.Redirect(http.StatusSeeOther, "/login?error=google") }
	if err != nil || host == "" || len(flow) != 3 || flow[0] == "" || flow[0] != c.Query("state") || c.Query("code") == "" {
		fail()
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	p, err := s.exchange(ctx, "https://"+host+"/api/v1/auth/callback", c.Query("code"), flow[1])
	if err != nil {
		fail()
		return
	}
	ctx = db.VerifiedLogin(ctx, p.Email)
	if host == vendorHost {
		member, err := s.Customers.Member(ctx, p.Email)
		if err != nil {
			fail()
			return
		}
		if !member.Owner && !member.Chef && !member.Driver {
			c.Redirect(http.StatusSeeOther, "/login?error=access")
			return
		}
	}
	u, err := s.Customers.SignIn(ctx, p.Email, p.Name, referral)
	if errors.Is(err, customers.ErrReferral) {
		c.Redirect(http.StatusSeeOther, "/login?error=referral")
		return
	}
	if err != nil {
		fail()
		return
	}
	next := destination(host, flow[2])
	if host == vendorHost && !u.IsAdmin {
		switch {
		case u.IsChef:
			next = "/admin/queue"
		case u.IsDriver:
			next = "/admin/deliveries"
		default:
			c.Redirect(http.StatusSeeOther, "/login?error=access")
			return
		}
	}
	s.startPortalSession(c, u.ID, u.Email, p.Picture, next)
}

func (s *Server) startPortalSession(c *gin.Context, id, email, picture, next string) {
	const lifetime = 12 * time.Hour
	token, err := s.Signer.IssueWithPicture(id, email, picture, lifetime)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/login?error=google")
		return
	}
	cookie(c, sessionKey, token, int(lifetime/time.Second))
	c.Redirect(http.StatusSeeOther, next)
}
