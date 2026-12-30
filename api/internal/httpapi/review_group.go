package httpapi

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

const reviewGroupKey = "marketing_review_group"

var groupInvite = regexp.MustCompile(`^https://chat\.whatsapp\.com/[A-Za-z0-9_-]{22}$`)

func (s *Server) reviewGroup(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if c.GetHeader("X-MD-Mobile") != "" {
		c.AbortWithStatus(403)
		return
	}
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodPut {
		var input struct {
			Invite string `json:"invite"`
		}
		if !connectorJSON(c, &input, 512) {
			return
		}
		invite := strings.TrimSuffix(strings.TrimSpace(input.Invite), "?mode=gi_t")
		if !groupInvite.MatchString(invite) {
			c.JSON(400, gin.H{"error": "Use the original https://chat.whatsapp.com/ group invite."})
			return
		}
		if err := s.Secrets.Put(ctx, reviewGroupKey, invite); err != nil {
			s.fail(c, err)
			return
		}
		c.Status(204)
		return
	}
	invite, err := s.Secrets.Get(ctx, reviewGroupKey)
	if err != nil {
		s.fail(c, err)
		return
	}
	if !groupInvite.MatchString(invite) {
		c.AbortWithStatus(409)
		return
	}
	c.JSON(200, gin.H{"invite": invite})
}
