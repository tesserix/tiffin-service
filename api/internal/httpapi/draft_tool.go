package httpapi

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/marketing"
)

const (
	photoTool   = "submit_photo_campaign"
	libraryTool = "submit_library_campaign"
)

var libraryID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,180}$`)

func campaignDraftTool(name string) gin.H {
	fields := gin.H{
		"channel": gin.H{"type": "string", "enum": []string{"facebook", "whatsapp"}},
		"brief":   gin.H{"type": "string", "minLength": 1, "maxLength": 1000},
		"caption": gin.H{"type": "string", "minLength": 1, "maxLength": 3000},
	}
	required := []string{"brief", "channel", "caption"}
	description := "Text-only draft. Never use as a fallback for a requested photo."
	tool := gin.H{"name": name}
	switch name {
	case libraryTool:
		required = append(required, "drive_file_id")
		fields["drive_file_id"] = gin.H{"type": "string", "pattern": libraryID.String(), "description": "Exact file ID from the owner-provided Drive image link, not a folder or URL."}
		description = "Submit a finished caption with an existing JPEG or PNG in the Mother's Den marketing folder. Never guess IDs. No Drive changes."
	case photoTool:
		required = append(required, "photo")
		description = "Submit a finished caption with a required private ChatGPT file. Never use a sandbox path. If unavailable ask for an attachment or an existing marketing library image."
		tool["_meta"] = gin.H{"openai/fileParams": []string{"photo"}}
		fields["photo"] = gin.H{"type": "object", "description": "Attach the generated PNG or JPEG, up to 4 MB. Never paste URLs into the caption.",
			"additionalProperties": false, "required": []string{"download_url", "file_id"},
			"properties": gin.H{"download_url": gin.H{"type": "string"}, "file_id": gin.H{"type": "string"},
				"mime_type": gin.H{"type": "string"}, "file_name": gin.H{"type": "string"}}}
	}
	tool["description"] = description + " Owner review only. Use one clear action at https://mothersden.fe3dr.com/ . Verify portions and dates. On Revise correct at most twice. Never approve or publish."
	tool["inputSchema"] = gin.H{"type": "object", "additionalProperties": false, "required": required, "properties": fields}
	return tool
}

type draftArgs struct {
	Brief, Channel, Caption string
	DriveID                 string
	Photo                   struct {
		URL  string `json:"download_url"`
		ID   string `json:"file_id"`
		MIME string `json:"mime_type"`
		Name string `json:"file_name"`
	}
}

func parseCampaignArgs(name, client string, args map[string]json.RawMessage) (draftArgs, bool) {
	var in draftArgs
	if json.Unmarshal(args["brief"], &in.Brief) != nil || json.Unmarshal(args["channel"], &in.Channel) != nil ||
		strings.TrimSpace(in.Brief) == "" || len([]rune(in.Brief)) > 1000 || (in.Channel != "facebook" && in.Channel != "whatsapp") {
		return in, false
	}
	if name == "submit_campaign_brief" {
		return in, len(args) == 2
	}
	if json.Unmarshal(args["caption"], &in.Caption) != nil || strings.TrimSpace(in.Caption) == "" {
		return in, false
	}
	switch name {
	case libraryTool:
		valid := len(args) == 4 && json.Unmarshal(args["drive_file_id"], &in.DriveID) == nil && libraryID.MatchString(in.DriveID)
		return in, valid
	case "submit_campaign_draft":
		if len(args) == 3 {
			return in, true
		}
		// Support the previous ChatGPT schema while clients refresh their tools.
	case photoTool:
	default:
		return in, false
	}
	var fields map[string]json.RawMessage
	if client != "chatgpt" || len(args) != 4 || json.Unmarshal(args["photo"], &fields) != nil {
		return in, false
	}
	for k := range fields {
		switch k {
		case "file_id", "download_url", "mime_type", "file_name":
		default:
			return in, false
		}
	}
	valid := json.Unmarshal(args["photo"], &in.Photo) == nil && strings.TrimSpace(in.Photo.ID) != "" && validDraftDownload(in.Photo.URL)
	return in, valid
}

func revisionRequest(message string) gin.H {
	return gin.H{"isError": true, "content": []gin.H{{"type": "text", "text": "Revise before submitting again. " + message + " Nothing saved or published."}}}
}

func (s *Server) reviewFinishedDraft(c *gin.Context, svc *marketing.Service, args draftArgs, in *marketing.Input) gin.H {
	ctx := c.Request.Context()
	days, err := s.Menu.CustomerMenu(ctx)
	if err != nil {
		return revisionRequest("Menu unavailable. Wait for an owner to check the dates.")
	}
	if feedback := marketing.CheckCampaign(in.Channel, args.Caption, days); feedback != "" {
		return revisionRequest(feedback)
	}
	in.Copy = strings.TrimSpace(args.Caption)
	in.Review = "Rules checked · format, links and written menu dates. Owners must verify the offer, service details and any image."
	if svc.DraftCost() > 0 {
		review, err := svc.Draft(ctx, *in, days)
		if err != nil {
			return revisionRequest("Independent review unavailable. Stop and ask the owner to check the connection.")
		}
		if review.Held {
			return revisionRequest(review.Review)
		}
		in.Review = review.Review
	}
	if args.DriveID != "" {
		in.Image, err = svc.LibraryPhoto(ctx, args.DriveID)
		if err != nil {
			return revisionRequest("Ask the owner for an existing JPEG or PNG up to 3 MB in the marketing folder. Do not submit without the photo.")
		}
	} else if args.Photo.URL != "" {
		in.Image, err = s.importDraftPhoto(ctx, args.Photo.URL)
		if err != nil {
			return revisionRequest("Photo unavailable. Ask for a fresh PNG or JPEG attachment. Do not retry without a photo.")
		}
	}
	return nil
}
