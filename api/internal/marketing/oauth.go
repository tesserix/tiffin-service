package marketing

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/secrets"
)

const driveScope = "https://www.googleapis.com/auth/drive.readonly"

const exportScope = "https://www.googleapis.com/auth/drive.file"

type pendingConsent struct {
	Actor, State, Verifier, Target, Group, Registration string

	Expires int64
}

func supportsConsent(provider string) bool {
	return provider == "drive" || provider == "facebook" || provider == "whatsapp"
}

func registration(ctx context.Context, store *secrets.Store, provider string) (map[string]string, string, error) {
	if !supportsConsent(provider) {
		return nil, "", ErrInput
	}
	name := provider + "_app"
	value, err := store.Get(ctx, "marketing_"+name)
	var app map[string]string
	var cfg Config
	if err != nil || json.Unmarshal([]byte(value), &app) != nil || !cfg.apply(name, app) {
		return nil, "", ErrOffline
	}
	return app, base64.RawURLEncoding.EncodeToString(digest(value)), nil
}

func StartConsent(ctx context.Context, store *secrets.Store, actor, provider, callback, target, group string) (string, error) {
	app, fingerprint, err := registration(ctx, store, provider)
	if err != nil {
		return "", err
	}
	p := pendingConsent{Actor: actor, Target: target, Group: group, State: rand.Text() + rand.Text(),
		Registration: fingerprint, Expires: time.Now().Add(10 * time.Minute).Unix()}
	q := url.Values{"client_id": {app["client"]}, "redirect_uri": {callback}, "state": {p.State}, "response_type": {"code"}}
	endpoint := "https://www.facebook.com/" + app["version"] + "/dialog/oauth"
	switch provider {
	case "drive":
		if !fileID.MatchString(target) {
			return "", ErrInput
		}
		endpoint = "https://accounts.google.com/o/oauth2/v2/auth"
		p.Verifier = rand.Text() + rand.Text()
		q.Set("code_challenge_method", "S256")
		q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(digest(p.Verifier)))
		q.Set("scope", driveScope)
		if group == "export" {
			q.Set("scope", driveScope+" "+exportScope)
		}
		q.Set("access_type", "offline")
		q.Set("prompt", "select_account consent")
	case "facebook":
		if !digits.MatchString(target) {
			return "", ErrInput
		}
		q.Set("scope", "pages_show_list,pages_read_engagement,pages_manage_posts")
	case "whatsapp":
		if !digits.MatchString(target) || !groupID.MatchString(group) {
			return "", ErrInput
		}
		q.Set("config_id", app["config"])
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	if err := store.Put(ctx, "marketing_pending_"+provider, string(raw)); err != nil {
		return "", err
	}
	return endpoint + "?" + q.Encode(), nil
}

func (c Config) FinishConsent(ctx context.Context, store *secrets.Store, actor, provider, callback, state, code string) error {
	if !supportsConsent(provider) || code == "" || len(code) > 8192 || state == "" {
		return ErrInput
	}
	key := "marketing_pending_" + provider
	raw, err := store.Get(ctx, key)
	var p pendingConsent
	if err != nil || json.Unmarshal([]byte(raw), &p) != nil || p.Actor != actor || p.State != state || time.Now().Unix() >= p.Expires {
		return ErrInput
	}
	app, fingerprint, err := registration(ctx, store, provider)
	if err != nil || p.Registration != fingerprint {
		return ErrInput
	}
	fields, err := c.exchangeProvider(ctx, app, provider, callback, code, p)
	var validated Config
	if err != nil || !validated.apply(provider, fields) {
		return ErrOffline
	}
	value, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return store.ReplacePending(ctx, key, raw, "marketing_"+provider, string(value))
}

func DisconnectProvider(ctx context.Context, store *secrets.Store, provider string) error {
	if !supportsConsent(provider) {
		return ErrInput
	}
	return store.Disconnect(ctx, "marketing_pending_"+provider, "marketing_"+provider)
}

type providerToken struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
}

func (c Config) tokenRequest(ctx context.Context, endpoint string, form url.Values) (providerToken, error) {
	var token providerToken
	raw, err := c.request(ctx, endpoint, "", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()), 32768)
	if err != nil || json.Unmarshal(raw, &token) != nil || token.Access == "" {
		return providerToken{}, ErrOffline
	}
	return token, nil
}

func (c Config) exchangeProvider(ctx context.Context, app map[string]string, provider, callback, code string, p pendingConsent) (map[string]string, error) {
	form := url.Values{"client_id": {app["client"]}, "client_secret": {app["secret"]}, "redirect_uri": {callback}, "code": {code}}
	if provider == "drive" {
		form.Set("grant_type", "authorization_code")
		form.Set("code_verifier", p.Verifier)
		token, err := c.tokenRequest(ctx, "https://oauth2.googleapis.com/token", form)
		allowed := token.Scope == driveScope
		if p.Group == "export" {
			allowed = token.Scope == driveScope+" "+exportScope || token.Scope == exportScope+" "+driveScope
		}
		if err != nil || token.Refresh == "" || !allowed {
			return nil, ErrOffline
		}
		var folder struct {
			driveFile
			Capabilities struct{ CanListChildren, CanAddChildren bool }
		}
		data, err := c.request(ctx, driveBase+"/"+p.Target+"?supportsAllDrives=true&fields=id,mimeType,trashed,capabilities(canListChildren,canAddChildren)", token.Access, "", nil, 8192)
		if err != nil || json.Unmarshal(data, &folder) != nil || folder.ID != p.Target || folder.Trashed ||
			folder.MimeType != "application/vnd.google-apps.folder" || !folder.Capabilities.CanListChildren {
			return nil, ErrOffline
		}
		fields := map[string]string{"folder": p.Target, "client": app["client"], "secret": app["secret"], "refresh": token.Refresh}
		if p.Group == "export" {
			if !folder.Capabilities.CanAddChildren {
				return nil, ErrOffline
			}
			fields["export"] = "enabled"
		}
		return fields, nil
	}

	base := "https://graph.facebook.com/" + app["version"] + "/"
	token, err := c.tokenRequest(ctx, base+"oauth/access_token", form)
	if err != nil {
		return nil, err
	}
	fields := "id,display_phone_number"
	if provider == "facebook" {
		long := url.Values{"client_id": {app["client"]}, "client_secret": {app["secret"]},
			"grant_type": {"fb_exchange_token"}, "fb_exchange_token": {token.Access}}
		token, err = c.tokenRequest(ctx, base+"oauth/access_token", long)
		if err != nil {
			return nil, err
		}
		fields = "id,access_token"
	}
	var asset struct {
		ID     string
		Access string `json:"access_token"`
		Number string `json:"display_phone_number"`
	}
	data, err := c.request(ctx, base+p.Target+"?fields="+fields, token.Access, "", nil, 16384)
	if err != nil || json.Unmarshal(data, &asset) != nil || asset.ID != p.Target {
		return nil, ErrOffline
	}
	if provider == "facebook" {
		return map[string]string{"page": p.Target, "version": app["version"], "token": asset.Access}, nil
	}
	if asset.Number == "" {
		return nil, ErrOffline
	}
	return map[string]string{"phone": p.Target, "group": p.Group, "version": app["version"], "token": token.Access}, nil
}
