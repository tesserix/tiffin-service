package marketing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/textproto"
	"strings"

	"github.com/jackc/pgx/v5"
)

// One pre-generated Drive ID per approved revision makes retries safe even
// when the response is lost after Google has committed the upload.
func (s *Service) ExportApproved(ctx context.Context, who Actor, id string, rev int) error {
	if !uuid.MatchString(id) || rev < 1 {
		return ErrInput
	}
	var key, assigned string
	var done bool
	check := func(candidate string) error {
		return s.owner(ctx, who, func(tx pgx.Tx) error {
			err := tx.QueryRow(ctx, `update marketing_posts set export_id=case when export_id='' then $3 else export_id end
				where id=$1 and revision=$2 and marketing_ready(id) and image like 'private:%'
				returning image,export_id,exported`, id, rev, candidate).Scan(&key, &assigned, &done)
			if err == pgx.ErrNoRows {
				return ErrConflict
			}
			return err
		})
	}
	if err := check(""); err != nil || done {
		return err
	}
	if !s.driveEnabled() || !s.DriveExport {
		return ErrOffline
	}
	data, _, err := s.privatePhoto(ctx, key)
	if err != nil {
		return err
	}
	token, err := s.driveToken(ctx)
	if err != nil {
		return err
	}
	if assigned == "" {
		b, err := s.request(ctx, driveBase+"/generateIds?count=1&space=drive", token, "", nil, 4096)
		var result struct{ IDs []string }
		if err != nil || json.Unmarshal(b, &result) != nil || len(result.IDs) != 1 || !fileID.MatchString(result.IDs[0]) {
			return ErrOffline
		}
		assigned = result.IDs[0]
	}
	if err := check(assigned); err != nil || done {
		return err
	}
	name := fmt.Sprintf("Mothers-Den-%s-v%d.jpg", id, rev)
	if err := s.uploadApproved(ctx, token, assigned, name, data); err != nil {
		// Never accept a duplicate conflict without checking the existing file.
		b, err := s.request(ctx, driveBase+"/"+assigned+"?fields=id,parents,trashed,sha256Checksum", token, "", nil, 4096)
		var file struct {
			driveFile
			SHA256Checksum string
		}
		if err != nil || json.Unmarshal(b, &file) != nil || file.Trashed || file.ID != assigned ||
			len(file.Parents) != 1 || file.Parents[0] != s.Folder || "private:"+file.SHA256Checksum != key {
			return ErrDelivery
		}
	}
	return s.owner(ctx, who, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "update marketing_posts set exported=true where id=$1 and revision=$2 and image=$3 and export_id=$4", id, rev, key, assigned)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return err
	})
}

func (c Config) uploadApproved(ctx context.Context, token, id, name string, data []byte) error {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	meta, err := writer.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json"}})
	if err != nil {
		return err
	}
	if err := json.NewEncoder(meta).Encode(map[string]any{"id": id, "name": name, "parents": []string{c.Folder}}); err != nil {
		return err
	}
	part, err := writer.CreatePart(textproto.MIMEHeader{"Content-Type": {"image/jpeg"}})
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	mime := strings.Replace(writer.FormDataContentType(), "form-data", "related", 1)
	out, err := c.request(ctx, "https://www.googleapis.com/upload/drive/v3/files?uploadType=multipart&supportsAllDrives=true&fields=id", token, mime, &body, 4096)
	var result struct{ ID string }
	if err != nil || json.Unmarshal(out, &result) != nil || result.ID != id {
		return ErrDelivery
	}
	return nil
}
