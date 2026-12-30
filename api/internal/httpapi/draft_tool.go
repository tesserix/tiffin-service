package httpapi

import (
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/marketing"
)

func campaignDraftTool(client string) gin.H {
	fields := gin.H{
		"channel": gin.H{"type": "string", "enum": []string{"facebook", "whatsapp"}},
		"brief":   gin.H{"type": "string", "minLength": 1, "maxLength": 1000},
		"caption": gin.H{"type": "string", "minLength": 1, "maxLength": 3000},
	}
	tool := gin.H{
		"name": "submit_campaign_draft",
		"description": "Create the finished post and requested photo FIRST. Submit for private Mother’s Den review. " +
			"Use warm Australian English, one audience and a clear action at https://mothersden.fe3dr.com/ . " +
			"Check dates, claims, audience, benefit, voice, CTA and visual accuracy. Never invent offers. " +
			"On Revise, correct the draft and resubmit at most twice. No approvals, Drive upload or publishing.",
		"inputSchema": gin.H{"type": "object", "additionalProperties": false, "required": []string{"brief", "channel", "caption"}, "properties": fields},
	}
	if client == "chatgpt" {
		tool["_meta"] = gin.H{"openai/fileParams": []string{"photo"}}
		fields["photo"] = gin.H{"type": "object", "description": "Attach the generated PNG or JPEG, up to 4 MB. Never paste URLs into the caption.",
			"additionalProperties": false, "required": []string{"download_url", "file_id"},
			"properties": gin.H{"download_url": gin.H{"type": "string"}, "file_id": gin.H{"type": "string"},
				"mime_type": gin.H{"type": "string"}, "file_name": gin.H{"type": "string"}}}
	}
	return tool
}

type draftArgs struct {
	Brief, Channel, Caption string
	Photo                   struct {
		URL string `json:"download_url"`
		ID  string `json:"file_id"`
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
	if name != "submit_campaign_draft" || json.Unmarshal(args["caption"], &in.Caption) != nil || strings.TrimSpace(in.Caption) == "" {
		return in, false
	}
	if photo, ok := args["photo"]; ok {
		valid := client == "chatgpt" && len(args) == 4 && json.Unmarshal(photo, &in.Photo) == nil && in.Photo.ID != "" && validDraftDownload(in.Photo.URL)
		return in, valid
	}
	return in, len(args) == 3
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
	if args.Photo.URL != "" {
		in.Image, err = s.importDraftPhoto(ctx, args.Photo.URL)
		if err != nil {
			return revisionRequest("Photo unavailable. Ask the owner to attach a private PNG or JPEG in Admin. Never use a public link.")
		}
	}
	return nil
}
