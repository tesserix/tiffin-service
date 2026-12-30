package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/db"
	"github.com/tesserix/tiffin-service/api/internal/marketing"
)

func marketingActor(c *gin.Context) marketing.Actor {
	return marketing.Actor{ID: claims(c).Sub, Email: claims(c).Email}
}

func (s *Server) marketingBoard(c *gin.Context) {
	data, err := s.Marketing.Board(c.Request.Context(), marketingActor(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Data(200, "application/json", data)
}

func (s *Server) marketingWrite(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 24000)
	var in marketing.Input
	if !bind(c, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 22*time.Second)
	defer cancel()
	svc, err := s.Marketing.Configured(ctx, s.Secrets, "drive", "facebook", "whatsapp")
	if err != nil {
		s.fail(c, err)
		return
	}
	if err := svc.Act(ctx, marketingActor(c), in, "owner"); err != nil {
		s.fail(c, err)
		return
	}
	if in.Action == "approve" && svc.DriveExport {
		err = svc.ExportApproved(ctx, marketingActor(c), in.ID, in.Revision)
		if err != nil && !errors.Is(err, marketing.ErrConflict) {
			c.JSON(503, gin.H{"error": "Approval recorded. Drive export unconfirmed. Check the folder and retry this revision."})
			return
		}
	}
	c.Status(204)
}

func (s *Server) marketingDraft(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 12000)
	var in marketing.Input
	if !bind(c, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 22*time.Second)
	defer cancel()
	svc, err := s.Marketing.Configured(ctx, s.Secrets, "drive", "agent")
	if err != nil {
		s.fail(c, err)
		return
	}
	cost := svc.DraftCost()
	if !svc.AcceptsModel(in.Model) {
		s.fail(c, marketing.ErrInput)
		return
	}
	if cost <= 0 {
		s.fail(c, marketing.ErrOffline)
		return
	}
	who := marketingActor(c)
	lease, err := svc.Reserve(ctx, who, "owner", "", in.Channel, in.Brief, cost)
	if err != nil {
		s.fail(c, err)
		return
	}
	defer svc.Release(ctx, who, lease)
	days, err := s.Menu.CustomerMenu(ctx)
	if err != nil {
		s.fail(c, err)
		return
	}
	draft, err := svc.Draft(ctx, in, days)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(200, draft)
}

func (s *Server) marketingAssets(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 18*time.Second)
	defer cancel()
	svc, err := s.Marketing.Configured(ctx, s.Secrets, "drive")
	if err != nil {
		s.fail(c, err)
		return
	}
	if key := c.Query("image"); key != "" {
		data, mime, err := svc.Image(ctx, key)
		if err != nil {
			s.fail(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.Data(200, mime, data)
		return
	}
	assets, err := svc.Library(ctx)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"assets": assets})
}

func (s *Server) marketingLeads(c *gin.Context) {
	ctx := c.Request.Context()
	cfg, err := s.Settings.Get(ctx)
	if err != nil {
		s.fail(c, err)
		return
	}
	leads, err := s.Marketing.Leads(ctx, cfg.Kitchen, cfg.DeliveryRadius.ThresholdKm)
	if err != nil {
		c.JSON(503, gin.H{"error": "Local listings unavailable. Try again later."})
		return
	}
	c.JSON(200, gin.H{"leads": leads})
}

// The Lambda Web Adapter passes the JSON body to Step Functions without HTTP status.
func (s *Server) marketingTask(c *gin.Context, task string, item marketing.Job) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 19*time.Second)
	defer cancel()
	svc, err := s.Marketing.Configured(db.MarketingWorker(ctx), s.Secrets, "facebook", "whatsapp", "drive")
	if err != nil {
		s.fail(c, err)
		return
	}
	if task == "marketing-due" {
		jobs, err := svc.Due(ctx)
		if err != nil {
			c.JSON(503, gin.H{"ok": false})
			return
		}
		if jobs == nil {
			jobs = []marketing.Job{}
		}
		c.JSON(200, gin.H{"ok": true, "jobs": jobs})
		return
	}
	if err := svc.Dispatch(ctx, item); err != nil {
		c.JSON(503, gin.H{"ok": false})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s *Server) saveConnection(c *gin.Context) {
	if c.GetHeader("X-MD-Mobile") != "" {
		c.AbortWithStatus(403)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 24000)
	var fields map[string]string
	if !bind(c, &fields) {
		return
	}
	if err := marketing.SaveConnection(c.Request.Context(), s.Secrets, c.Param("provider"), fields); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(204)
}

func (s *Server) marketingStatus(c *gin.Context) {
	ctx := c.Request.Context()
	svc, err := s.Marketing.Configured(ctx, s.Secrets, "drive", "agent", "facebook", "whatsapp", "claude", "chatgpt")
	if err != nil {
		s.fail(c, err)
		return
	}
	status := svc.Status()
	status["drive_export"] = svc.DriveExport
	status["agent"] = svc.DraftCost() > 0
	status["models"] = svc.Routes()
	status["draft_cents"] = svc.DraftCost()
	entries, err := s.Secrets.List(ctx)
	if err != nil {
		s.fail(c, err)
		return
	}
	for _, entry := range entries {
		switch entry.Name {
		case reviewGroupKey:
			status["review_group"] = true
		case "marketing_drive_app", "marketing_facebook_app", "marketing_whatsapp_app":
			status[entry.Name[len("marketing_"):]] = true
		}
	}
	status["facebook_saved"] = svc.PageToken != ""
	status["whatsapp_saved"] = svc.WhatsAppToken != ""
	status["agent_saved"] = svc.WorkerToken != ""
	c.JSON(200, status)
}

func (s *Server) providerConsent(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if c.GetHeader("X-MD-Mobile") != "" {
		c.AbortWithStatus(403)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	provider := c.Param("provider")
	if c.Request.Method == http.MethodDelete {
		if err := marketing.DisconnectProvider(ctx, s.Secrets, provider); err != nil {
			s.fail(c, err)
			return
		}
		c.Status(204)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 12000)
	var in struct{ Target, Group, State, Code string }
	if !bind(c, &in) {
		return
	}
	callback := issuer + "/admin/marketing"
	if provider != "drive" {
		callback += "?provider=meta"
	}
	switch c.Param("action") {
	case "start":
		link, err := marketing.StartConsent(ctx, s.Secrets, claims(c).Sub, provider, callback, in.Target, in.Group)
		if err != nil {
			s.fail(c, err)
			return
		}
		c.JSON(200, gin.H{"url": link})
	case "finish":
		if err := s.Marketing.FinishConsent(ctx, s.Secrets, claims(c).Sub, provider, callback, in.State, in.Code); err != nil {
			s.fail(c, err)
			return
		}
		c.Status(204)
	default:
		c.AbortWithStatus(404)
	}
}

func (s *Server) marketingSecurity(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if c.GetHeader("X-MD-Mobile") != "" {
		c.AbortWithStatus(403)
		return
	}
	ctx := c.Request.Context()
	who := marketingActor(c)
	if c.Request.Method == http.MethodPost {
		var in struct{ Action string }
		if !connectorJSON(c, &in, 512) {
			return
		}
		if err := s.Marketing.Control(ctx, who, in.Action); err != nil {
			s.fail(c, err)
			return
		}
		c.Status(204)
		return
	}
	svc, err := s.Marketing.Configured(ctx, s.Secrets, "agent")
	if err != nil {
		s.fail(c, err)
		return
	}
	data, err := svc.Security(ctx, who)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Data(200, "application/json", data)
}
