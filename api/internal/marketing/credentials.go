package marketing

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/tesserix/tiffin-service/api/internal/secrets"
)

var providerFields = map[string][]string{
	"drive_app":    {"client", "secret"},
	"facebook_app": {"client", "secret", "version"},
	"whatsapp_app": {"client", "secret", "version", "config"},

	"drive":    {"folder", "client", "secret", "refresh"},
	"agent":    {"token"},
	"facebook": {"page", "token", "version"},
	"whatsapp": {"phone", "group", "token", "version"},
	"claude":   {"callback"},
	"chatgpt":  {"callback"},
}

func (c *Config) apply(provider string, fields map[string]string) bool {
	keys, ok := providerFields[provider]
	if provider == "drive" && fields["export"] == "enabled" {
		keys = append(keys, "export")
		c.DriveExport = true
	}
	if !ok || len(fields) != len(keys) {
		return false
	}
	for _, k := range keys {
		v := fields[k]
		if v == "" || len(v) > 8192 || strings.ContainsAny(v, "\r\n\x00") || strings.TrimSpace(v) != v {
			return false
		}
	}
	switch provider {
	case "drive_app":
		return strings.HasSuffix(fields["client"], ".apps.googleusercontent.com")
	case "facebook_app", "whatsapp_app":
		return digits.MatchString(fields["client"]) && graphAPI.MatchString(fields["version"]) &&
			(provider == "facebook_app" || digits.MatchString(fields["config"]))
	case "drive":
		c.Folder, c.GoogleClient, c.GoogleSecret, c.GoogleRefresh = fields["folder"], fields["client"], fields["secret"], fields["refresh"]
		return c.driveEnabled()
	case "agent":
		c.WorkerToken = fields["token"]
		return len(c.WorkerToken) >= 32
	case "facebook":
		c.Page, c.PageToken, c.Graph = fields["page"], fields["token"], fields["version"]
		return digits.MatchString(c.Page) && graphAPI.MatchString(c.Graph)
	case "whatsapp":
		c.Phone, c.Group, c.WhatsAppToken, c.WhatsAppGraph = fields["phone"], fields["group"], fields["token"], fields["version"]
		return digits.MatchString(c.Phone) && groupID.MatchString(c.Group) && graphAPI.MatchString(c.WhatsAppGraph)
	case "claude":
		c.ClaudeCallback = fields["callback"]
	case "chatgpt":
		c.ChatGPTCallback = fields["callback"]
	}
	return c.callback(provider) != ""
}

func SaveConnection(ctx context.Context, store *secrets.Store, provider string, fields map[string]string) error {
	var cfg Config
	if fields["export"] != "" || !cfg.apply(provider, fields) {
		return secrets.ErrInvalid
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return store.Put(ctx, "marketing_"+provider, string(raw))
}

// Each request owns its configuration. In-flight requests never mutate shared credentials.
func (s *Service) Configured(ctx context.Context, store *secrets.Store, providers ...string) (*Service, error) {
	names := make([]string, 0, len(providers))
	for _, provider := range providers {
		if provider == "agent" && s.Worker == privateWorker {
			provider = "solo"
		}
		names = append(names, "marketing_"+provider)
	}
	values, err := store.Selected(ctx, names)
	if err != nil {
		return nil, ErrOffline
	}
	instance := *s
	for key, value := range values {
		var fields map[string]string
		if json.Unmarshal([]byte(value), &fields) != nil {
			return nil, ErrOffline
		}
		if key == "marketing_solo" && s.Worker == privateWorker {
			instance.soloID, instance.soloSecret = fields["client"], fields["secret"]
			continue
		}
		if !instance.apply(strings.TrimPrefix(key, "marketing_"), fields) {
			return nil, ErrOffline
		}
	}
	return &instance, nil
}
