package marketing

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func TestCuratedLibraryAndPhotoPublication(t *testing.T) {
	ctx := context.Background()
	cfg := RuntimeConfig()
	cfg.Folder, cfg.GoogleClient, cfg.GoogleSecret, cfg.GoogleRefresh = "curated", "client", "secret", "refresh"
	cfg.Graph, cfg.Enabled, cfg.Page, cfg.PageToken = "v25.0", true, "123", "page"
	cfg.Phone, cfg.Group, cfg.WhatsAppToken = "456", "group", "phone"
	parent := "curated"
	content := "\x89PNG\r\n\x1a\nfixture"
	cfg.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Host + r.URL.Path {
		case "oauth2.googleapis.com/token":
			if r.FormValue("refresh_token") != "refresh" {
				t.Fatal("missing refresh")
			}
			body = `{"access_token":"drive"}`
		case "www.googleapis.com/drive/v3/files":
			if !strings.Contains(r.URL.Query().Get("q"), "'curated' in parents") {
				t.Fatal("wrong folder")
			}
			body = `{"files":[{"id":"meal","version":"1","mimeType":"image/png"},{"id":"tone","version":"2","name":"skill-local","mimeType":"text/plain"},{"id":"ignore","version":"1","mimeType":"application/pdf"}]}`
		case "www.googleapis.com/drive/v3/files/meal":
			if r.Header.Get("Authorization") != "Bearer drive" {
				t.Fatal("wrong principal")
			}
			body = `{"id":"meal","version":"1","mimeType":"image/png","parents":["` + parent + `"]}`
			if r.URL.Query().Get("alt") == "media" {
				body = content
			}
		case "graph.facebook.com/v25.0/123/photos", "graph.facebook.com/v25.0/456/media":
			if err := r.ParseMultipartForm(4096); err != nil {
				t.Fatal(err)
			}
			if len(r.MultipartForm.File) != 1 {
				t.Fatal("missing attachment")
			}
			body = `{"id":"asset"}`
		case "graph.facebook.com/v25.0/456/messages":
			payload, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(payload), `"to":"group"`) || !strings.Contains(string(payload), "Lunch") {
				t.Fatal("wrong target or message")
			}
			body = `{"messages":[{"id":"posted"}]}`
		default:
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	files, err := cfg.Library(ctx)
	if err != nil || len(files) != 2 || files[1].Kind != "skill" || files[0].Key != "meal:1" {
		t.Fatal(files, err)
	}
	for _, job := range []delivery{{Channel: "facebook", Image: "meal:1"}, {Channel: "whatsapp", Image: "meal:1"}, {Channel: "whatsapp"}} {
		job.Copy = "Lunch"
		if id, err := cfg.publish(ctx, job); err != nil || id == "" {
			t.Fatal(id, err)
		}
	}
	if _, _, err := cfg.Image(ctx, "meal:2"); err == nil {
		t.Fatal("changed image accepted")
	}
	content = "<html>"
	if _, _, err := cfg.Image(ctx, "meal:1"); err == nil {
		t.Fatal("wrong MIME accepted")
	}
	parent = "private"
	if _, _, err := cfg.Image(ctx, "meal:1"); err != ErrConflict {
		t.Fatal("wrong folder accepted")
	}
}

func TestDeliveryRequiresFreshTeamAndNeverRetriesAmbiguousResult(t *testing.T) {
	ctx := context.Background()
	// testdb uses a plain pool without the production identity hook. Use
	// worker scope outside the transaction-local owner requests in this test.
	cfg := testdb.New(t).Config()
	cfg.ConnConfig.RuntimeParams["md.scope"] = "marketing"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := Service{Pool: pool, Config: Config{Enabled: true, Page: "123", PageToken: "token", Graph: "v25.0"}}
	who := Actor{Email: "owner@example.test"}
	if err := s.Pool.QueryRow(ctx, "insert into users(email) values($1) returning id", who.Email).Scan(&who.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, "insert into admin_emails values($1)", who.Email); err != nil {
		t.Fatal(err)
	}
	peer := Actor{Email: "peer@example.test"}
	if err := pool.QueryRow(ctx, "insert into users(email) values($1) returning id", peer.Email).Scan(&peer.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "insert into admin_emails values($1)", peer.Email); err != nil {
		t.Fatal(err)
	}
	in := Input{ID: who.ID, Channel: "facebook", Brief: "Dinner", Copy: "Dinner menu"}
	act := func(action string, expected error) {
		t.Helper()
		in.Action = action
		if err := s.Act(ctx, who, in, "owner"); err != expected {
			t.Fatalf("%s got %v want %v", action, err, expected)
		}
	}
	act("save", nil)
	in.Revision++
	act("approve", nil)
	if err := s.Act(ctx, peer, in, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, "insert into role_changes values(default,$1,$1,true,false,false)", who.ID); err != nil {
		t.Fatal(err)
	}
	act("publish", ErrConflict)
	act("save", nil)
	in.Revision++
	act("approve", nil)
	if err := s.Act(ctx, peer, in, "owner"); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.client = &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, io.ErrUnexpectedEOF
	})}
	act("publish", nil)
	act("publish", ErrConflict)
	jobs, err := s.Due(ctx)
	if err != nil || len(jobs) != 1 || calls != 0 {
		t.Fatal("expected one queued delivery", err)
	}
	job := jobs[0]
	stale := job
	stale.Revision--
	if err := s.Dispatch(ctx, stale); err != nil || calls != 0 {
		t.Fatal("stale claim", err)
	}
	if err := s.Dispatch(ctx, job); err != ErrDelivery || calls != 1 {
		t.Fatal("ambiguous send", err)
	}
	if err := s.Dispatch(ctx, job); err != nil || calls != 1 {
		t.Fatal("replay", err)
	}
	if jobs, err := s.Due(ctx); err != nil || len(jobs) != 0 {
		t.Fatal("retried uncertain post", err)
	}
	board, err := s.Board(ctx, who)
	if err != nil || !strings.Contains(string(board), "uncertain") {
		t.Fatal("missing review state", err)
	}
	if _, err := pool.Exec(ctx, "update marketing_posts set state='sending',updated=now()-interval '3 minutes' where id=$1", who.ID); err != nil {
		t.Fatal(err)
	}
	if jobs, err := s.Due(ctx); err != nil || len(jobs) != 0 {
		t.Fatal("orphaned claim should never be resent", err)
	}
	board, err = s.Board(ctx, who)
	if err != nil || !strings.Contains(string(board), "uncertain") {
		t.Fatal("orphaned claim was not flagged", err)
	}
}

func TestApprovedDriveUploadUsesFixedIDAndFolder(t *testing.T) {
	cfg := RuntimeConfig()
	cfg.Folder = "curated"
	cfg.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "www.googleapis.com" || r.URL.Path != "/upload/drive/v3/files" || r.URL.Query().Get("uploadType") != "multipart" {
			t.Fatal("unexpected upload destination")
		}
		body, _ := io.ReadAll(r.Body)
		for _, expected := range []string{`"id":"stable"`, `"parents":["curated"]`, "image/jpeg", "photo-bytes"} {
			if !strings.Contains(string(body), expected) {
				t.Fatal("missing upload field", expected)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"stable"}`))}, nil
	})
	if err := cfg.uploadApproved(t.Context(), "token", "stable", "post-v1.jpg", []byte("photo-bytes")); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryPhotoOnlyReadsSelectedVersion(t *testing.T) {
	cfg := RuntimeConfig()
	cfg.Folder, cfg.GoogleClient, cfg.GoogleSecret, cfg.GoogleRefresh = "marketing", "client", "secret", "refresh"
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	metadata := `{"id":"meal","version":"7","mimeType":"image/png","parents":["marketing"]}`
	content := buf.String()
	cfg.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		body := metadata
		switch {
		case r.URL.Host == "oauth2.googleapis.com":
			body = `{"access_token":"fixture"}`
		case r.Method != http.MethodGet:
			t.Fatal("Drive write attempted")
		case r.URL.Path == "/drive/v3/files":
			body = `{"files":[{"id":"meal","version":"7","mimeType":"image/png"}]}`
		case r.URL.Path != "/drive/v3/files/meal":
			t.Fatal("unexpected file lookup")
		case r.URL.Query().Get("alt") == "media":
			body = content
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	ctx := context.Background()
	if key, err := cfg.LibraryPhoto(ctx, "meal"); err != nil || key != "meal:7" {
		t.Fatal("expected pinned library photo", err)
	}
	for _, id := range []string{"missing", "private:other", "../meal"} {
		if _, err := cfg.LibraryPhoto(ctx, id); err == nil {
			t.Fatal("non-library image accepted")
		}
	}
	content = content[:12]
	if _, err := cfg.LibraryPhoto(ctx, "meal"); err == nil {
		t.Fatal("corrupt photo accepted")
	}
	content = buf.String()
	metadata = strings.Replace(metadata, "marketing", "outside", 1)
	if _, err := cfg.LibraryPhoto(ctx, "meal"); err == nil {
		t.Fatal("moved photo accepted")
	}
}
