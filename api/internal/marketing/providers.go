package marketing

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/menu"
)

type Config struct {
	privateAccess

	Photos      PhotoStore
	DriveExport bool

	ChatGPTCallback, ClaudeCallback string

	Worker, WorkerToken string

	Folder, GoogleClient, GoogleSecret, GoogleRefresh string

	Graph, Page, PageToken, Phone, Group, WhatsAppToken, WhatsAppGraph string

	Enabled bool
	client  *http.Client
}

func RuntimeConfig() Config {
	chatgpt, claude := os.Getenv("MARKETING_CHATGPT_CALLBACK"), os.Getenv("MARKETING_CLAUDE_CALLBACK")
	if chatgpt == "" {
		chatgpt = "https://chatgpt.com/connector_platform_oauth_redirect"
	}
	if claude == "" {
		claude = "https://claude.ai/api/mcp/auth_callback"
	}
	return Config{
		ChatGPTCallback: chatgpt,
		ClaudeCallback:  claude,
		Worker:          os.Getenv("MARKETING_WORKER"),
		Folder:          os.Getenv("MARKETING_DRIVE_FOLDER"),
		GoogleClient:    os.Getenv("MARKETING_GOOGLE_CLIENT"),
		Graph:           os.Getenv("MARKETING_GRAPH_VERSION"),
		Page:            os.Getenv("MARKETING_FACEBOOK_PAGE"),
		Phone:           os.Getenv("MARKETING_WHATSAPP_PHONE"),
		Group:           os.Getenv("MARKETING_WHATSAPP_GROUP"),
		Enabled:         os.Getenv("MARKETING_PUBLISH") == "enabled" && os.Getenv("MARKETING_SCHEDULE") == "ENABLED",
		client:          &http.Client{Timeout: 16 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

var (
	digits   = regexp.MustCompile(`^[0-9]+$`)
	graphAPI = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
	groupID  = regexp.MustCompile(`^[a-zA-Z0-9_.@-]{1,120}$`)
)

func (c Config) graphVersion(channel string) string {
	if channel == "whatsapp" && c.WhatsAppGraph != "" {
		return c.WhatsAppGraph
	}
	return c.Graph
}

func (c Config) destination(channel string) string {
	if !c.Enabled || !graphAPI.MatchString(c.graphVersion(channel)) {
		return ""
	}
	if channel == "facebook" && digits.MatchString(c.Page) && c.PageToken != "" {
		return c.Page
	}
	if channel == "whatsapp" && digits.MatchString(c.Phone) && groupID.MatchString(c.Group) && c.WhatsAppToken != "" {
		return c.Phone + "/" + c.Group
	}
	return ""
}

func (c Config) Status() map[string]any {
	return map[string]any{"claude": c.callback("claude") != "", "chatgpt": c.callback("chatgpt") != "", "agent": c.agentEnabled(), "drive": c.driveEnabled(), "facebook": c.destination("facebook"), "whatsapp": c.destination("whatsapp")}
}

func (c Config) request(ctx context.Context, endpoint, token, mime string, body io.Reader, max int64) ([]byte, error) {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil || c.client == nil {
		return nil, ErrOffline
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if mime != "" {
		req.Header.Set("Content-Type", mime)
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, ErrOffline
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, ErrOffline
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || int64(len(b)) > max {
		return nil, ErrOffline
	}
	return b, nil
}

type Draft struct {
	Copy        string `json:"copy"`
	Review      string `json:"review"`
	Alternative string `json:"alternative"`
	Held        bool   `json:"held"`
}

func (c Config) agentEnabled() bool {
	if c.Worker == privateWorker {
		return c.Identity != nil && c.soloID != "" && c.soloSecret != "" && len(enabledModels()) > 0
	}
	u, err := url.Parse(c.Worker)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && c.WorkerToken != ""
}

func (c Config) Draft(ctx context.Context, in Input, days []menu.Day) (Draft, error) {
	if !c.agentEnabled() {
		return Draft{}, ErrOffline
	}
	if !c.AcceptsModel(in.Model) || Unsafe(in.Brief) || strings.TrimSpace(in.Brief) == "" || len([]rune(in.Brief)) > 1000 || !validCopy(in.Channel, "") {
		return Draft{}, ErrInput
	}
	facts := map[string][]string{}
	for _, d := range days {
		if len(facts) >= 7 {
			break
		}
		for _, item := range d.Items {
			if len(facts[d.Date]) < 12 {
				facts[d.Date] = append(facts[d.Date], item.Name)
			}
		}
	}
	input := map[string]any{"channel": in.Channel, "brief": in.Brief, "menu": facts}
	if in.Copy != "" {
		if !validCopy(in.Channel, in.Copy) || Unsafe(in.Copy) {
			return Draft{}, ErrInput
		}
		input["caption"] = in.Copy
	}
	for kind, key := range map[string]string{"template": in.Template, "skill": in.Skill} {
		if key != "" {
			data, _, err := c.asset(ctx, key, kind)
			if err != nil {
				return Draft{}, err
			}
			if Unsafe(string(data)) {
				return Draft{}, ErrGuard
			}
			input[kind] = string(data)
		}
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return Draft{}, ErrInput
	}
	var b []byte
	if c.Worker == privateWorker {
		b, err = c.invoke(ctx, in.Model, payload)
	} else {
		b, err = c.request(ctx, strings.TrimRight(c.Worker, "/")+"/v1/draft", c.WorkerToken, "application/json", bytes.NewReader(payload), 16384)
	}
	var d Draft
	if err != nil || json.Unmarshal(b, &d) != nil || strings.TrimSpace(d.Copy) == "" || !validCopy(in.Channel, d.Copy) || !validCopy(in.Channel, d.Alternative) ||
		(in.Copy != "" && d.Copy != in.Copy) || strings.TrimSpace(d.Review) == "" || len([]rune(d.Review)) > 1200 {
		return Draft{}, ErrOffline
	}
	if Unsafe(d.Copy) || Unsafe(d.Review) || Unsafe(d.Alternative) {
		return Draft{}, ErrGuard
	}
	return d, nil
}

func (c Config) publish(ctx context.Context, job delivery) (string, error) {
	if c.destination(job.Channel) == "" || !validCopy(job.Channel, job.Copy) || job.Copy == "" {
		return "", ErrConflict
	}
	base := "https://graph.facebook.com/" + c.graphVersion(job.Channel) + "/"
	var photo []byte
	var mime string
	if job.Image != "" {
		var err error
		photo, mime, err = c.Image(ctx, job.Image)
		if err != nil {
			return "", err
		}
	}
	var result struct {
		ID       string                `json:"id"`
		Messages []struct{ ID string } `json:"messages"`
	}
	if job.Channel == "facebook" {
		endpoint := base + c.Page + "/feed"
		var body io.Reader = strings.NewReader(url.Values{"message": {job.Copy}}.Encode())
		content := "application/x-www-form-urlencoded"
		if photo != nil {
			endpoint = base + c.Page + "/photos"
			body, content = upload(photo, mime, "source", map[string]string{"caption": job.Copy})
		}
		b, err := c.request(ctx, endpoint, c.PageToken, content, body, 8192)
		if err != nil || json.Unmarshal(b, &result) != nil || result.ID == "" {
			return "", ErrDelivery
		}
		return result.ID, nil
	}
	message := map[string]any{"messaging_product": "whatsapp", "recipient_type": "group", "to": c.Group}
	if photo == nil {
		message["type"], message["text"] = "text", map[string]string{"body": job.Copy}
	} else {
		body, content := upload(photo, mime, "file", map[string]string{"messaging_product": "whatsapp", "type": mime})
		b, err := c.request(ctx, base+c.Phone+"/media", c.WhatsAppToken, content, body, 8192)
		if err != nil || json.Unmarshal(b, &result) != nil || result.ID == "" {
			return "", ErrDelivery
		}
		message["type"], message["image"] = "image", map[string]string{"id": result.ID, "caption": job.Copy}
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return "", ErrInput
	}
	b, err := c.request(ctx, base+c.Phone+"/messages", c.WhatsAppToken, "application/json", bytes.NewReader(payload), 8192)
	if err != nil || json.Unmarshal(b, &result) != nil || len(result.Messages) != 1 || result.Messages[0].ID == "" {
		return "", ErrDelivery
	}
	return result.Messages[0].ID, nil
}

func upload(photo []byte, mime, field string, fields map[string]string) (io.Reader, string) {
	buf := new(bytes.Buffer)
	w := multipart.NewWriter(buf)
	for k, v := range fields {
		w.WriteField(k, v)
	}
	part, err := w.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="` + field + `"; filename="meal.` + strings.TrimPrefix(mime, "image/") + `"`},
		"Content-Type":        {mime},
	})
	if err != nil {
		return nil, ""
	}
	part.Write(photo)
	w.Close()
	return buf, w.FormDataContentType()
}
