package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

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
	if err := s.Marketing.Act(ctx, marketingActor(c), in, "owner"); err != nil {
		s.fail(c, err)
		return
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
	days, err := s.Menu.CustomerMenu(ctx)
	if err != nil {
		s.fail(c, err)
		return
	}
	draft, err := s.Marketing.Draft(ctx, in, days)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(200, draft)
}

func (s *Server) marketingAssets(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 18*time.Second)
	defer cancel()
	if key := c.Query("image"); key != "" {
		data, mime, err := s.Marketing.Image(ctx, key)
		if err != nil {
			s.fail(c, err)
			return
		}
		c.Data(200, mime, data)
		return
	}
	assets, err := s.Marketing.Library(ctx)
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
	if task == "marketing-due" {
		jobs, err := s.Marketing.Due(ctx)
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
	if err := s.Marketing.Dispatch(ctx, item); err != nil {
		c.JSON(503, gin.H{"ok": false})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
