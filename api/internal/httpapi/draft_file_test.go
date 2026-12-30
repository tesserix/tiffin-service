package httpapi

import "testing"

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
