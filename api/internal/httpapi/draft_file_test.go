package httpapi

import (
	"encoding/json"
	"testing"
)

func TestChatGPTAttachmentSource(t *testing.T) {
	for _, raw := range []string{"http://files.oaiusercontent.com/f", "https://files.oaiusercontent.com.other.test/f", "https://localhost/f", "https://user@files.oaiusercontent.com/f", "https://files.oaiusercontent.com:8080/f"} {
		if validDraftDownload(raw) {
			t.Fatal("unexpected attachment source")
		}
	}
	if !validDraftDownload("https://files.oaiusercontent.com/file-fixture?sig=test") {
		t.Fatal("hosted attachment refused")
	}
}

func TestPhotoCampaignRequiresOneTrustedSource(t *testing.T) {
	for _, tc := range []struct {
		tool, client, extra string
		ok                  bool
	}{
		{"submit_library_campaign", "claude", `,"drive_file_id":"meal_1"`, true},
		{"submit_library_campaign", "chatgpt", `,"drive_file_id":"meal_1"`, true},
		{"submit_library_campaign", "claude", "", false},
		{"submit_library_campaign", "claude", `,"drive_file_id":"../other"`, false},
		{"submit_library_campaign", "claude", `,"drive_file_id":"meal","delete":true`, false},
		{"submit_photo_campaign", "chatgpt", "", false},
		{"submit_photo_campaign", "chatgpt", `,"photo":{"file_id":"f","download_url":"sandbox:/mnt/data/f.jpg"}`, false},
		{"submit_photo_campaign", "claude", `,"photo":{"file_id":"f","download_url":"https://files.oaiusercontent.com/f"}`, false},
		{"submit_photo_campaign", "chatgpt", `,"photo":{"file_id":"f","download_url":"https://files.oaiusercontent.com/f"}`, true},
		{"submit_photo_campaign", "chatgpt", `,"photo":{"file_id":"f","download_url":"https://files.oaiusercontent.com/f","overwrite":true}`, false},
	} {
		var args map[string]json.RawMessage
		if err := json.Unmarshal([]byte(`{"channel":"whatsapp","brief":"Dinner","caption":"Tonight"`+tc.extra+`}`), &args); err != nil {
			t.Fatal(err)
		}
		if _, ok := parseCampaignArgs(tc.tool, tc.client, args); ok != tc.ok {
			t.Errorf("%s %s %s accepted=%v", tc.tool, tc.client, tc.extra, ok)
		}
	}
}
