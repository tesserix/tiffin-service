package marketing

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const driveBase = "https://www.googleapis.com/drive/v3/files"

var (
	fileID   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,180}$`)
	assetKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,180}:[0-9]{1,24}$`)
)

type Asset struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type driveFile struct {
	ID, Name, Version, MimeType string
	Trashed                     bool
	Parents                     []string
}

func (f driveFile) kind() string {
	switch f.MimeType {
	case "image/jpeg", "image/png":
		return "image"
	case "text/plain", "text/markdown", "application/vnd.google-apps.document":
		if strings.HasPrefix(strings.ToLower(f.Name), "skill-") {
			return "skill"
		}
		return "template"
	}
	return ""
}

func (c Config) driveEnabled() bool {
	return fileID.MatchString(c.Folder) && c.GoogleClient != "" && c.GoogleSecret != "" && c.GoogleRefresh != ""
}

func (c Config) driveToken(ctx context.Context) (string, error) {
	if !c.driveEnabled() {
		return "", ErrOffline
	}
	form := url.Values{"client_id": {c.GoogleClient}, "client_secret": {c.GoogleSecret}, "refresh_token": {c.GoogleRefresh}, "grant_type": {"refresh_token"}}
	data, err := c.request(ctx, "https://oauth2.googleapis.com/token", "", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()), 16384)
	var out struct {
		Token string `json:"access_token"`
	}
	if err != nil || json.Unmarshal(data, &out) != nil || out.Token == "" {
		return "", ErrOffline
	}
	return out.Token, nil
}

func (c Config) Library(ctx context.Context) ([]Asset, error) {
	token, err := c.driveToken(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{"q": {"'" + c.Folder + "' in parents and trashed=false"}, "fields": {"nextPageToken,files(id,name,version,mimeType)"},
		"supportsAllDrives": {"true"}, "includeItemsFromAllDrives": {"true"}, "pageSize": {"100"}, "orderBy": {"name"}}
	assets := []Asset{}
	for page := 0; page < 5; page++ {
		data, err := c.request(ctx, driveBase+"?"+q.Encode(), token, "", nil, 512<<10)
		var result struct {
			Files         []driveFile
			NextPageToken string
		}
		if err != nil || json.Unmarshal(data, &result) != nil {
			return nil, ErrOffline
		}
		for _, f := range result.Files {
			if kind := f.kind(); kind != "" && assetKey.MatchString(f.ID+":"+f.Version) {
				assets = append(assets, Asset{f.ID + ":" + f.Version, f.Name, kind})
			}
		}
		if result.NextPageToken == "" {
			return assets, nil
		}
		q.Set("pageToken", result.NextPageToken)
	}
	return nil, ErrOffline
}

func (c Config) asset(ctx context.Context, key, kind string) ([]byte, string, error) {
	if !assetKey.MatchString(key) {
		return nil, "", ErrInput
	}
	token, err := c.driveToken(ctx)
	if err != nil {
		return nil, "", err
	}
	id, version, _ := strings.Cut(key, ":")
	base := driveBase + "/" + id
	check := func() (driveFile, error) {
		b, err := c.request(ctx, base+"?fields=id,name,mimeType,version,parents,trashed&supportsAllDrives=true", token, "", nil, 8192)
		var f driveFile
		if err != nil || json.Unmarshal(b, &f) != nil || f.Trashed || f.ID != id || f.Version != version ||
			len(f.Parents) != 1 || f.Parents[0] != c.Folder || f.kind() != kind {
			return driveFile{}, ErrConflict
		}
		return f, nil
	}
	f, err := check()
	if err != nil {
		return nil, "", err
	}
	endpoint := base + "?alt=media&supportsAllDrives=true"
	if f.MimeType == "application/vnd.google-apps.document" {
		endpoint = base + "/export?mimeType=text%2Fplain"
	}
	limit := int64(6000)
	if kind == "image" {
		limit = 3 << 20
	}
	data, err := c.request(ctx, endpoint, token, "", nil, limit)
	if err != nil || len(data) == 0 || (kind == "image" && http.DetectContentType(data) != f.MimeType) || (kind != "image" && !utf8.Valid(data)) {
		return nil, "", ErrOffline
	}
	if _, err := check(); err != nil {
		return nil, "", err
	}
	return data, f.MimeType, nil
}

func (c Config) Image(ctx context.Context, key string) ([]byte, string, error) {
	if strings.HasPrefix(key, "private:") {
		return c.privatePhoto(ctx, key)
	}
	return c.asset(ctx, key, "image")
}

// LibraryPhoto resolves only images visible in the configured library. Act
// checks the pinned version again before saving the review card.
func (c Config) LibraryPhoto(ctx context.Context, id string) (string, error) {
	if !fileID.MatchString(id) {
		return "", ErrInput
	}
	files, err := c.Library(ctx)
	if err != nil {
		return "", err
	}
	for _, file := range files {
		if file.Kind != "image" || !strings.HasPrefix(file.Key, id+":") {
			continue
		}
		data, _, err := c.asset(ctx, file.Key, "image")
		if err != nil {
			return "", err
		}
		if _, err := decodePhoto(data); err != nil {
			return "", err
		}
		return file.Key, nil
	}
	return "", ErrInput
}
