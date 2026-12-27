package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"

	"github.com/gin-gonic/gin"
)

// A ticket grants access to refresh signals only, never message contents.
// The room comes from the authenticated thread, never from a socket frame.
func (s *Server) socketTicket(c *gin.Context) {
	if s.SocketURL == "" || len(s.SocketKey) < 32 {
		c.Status(404)
		return
	}
	ctx := c.Request.Context()
	id, side := c.Param("id"), "staff"
	if id == "" {
		thread, err := s.Chat.ThreadFor(ctx, claims(c).Sub)
		if err != nil {
			s.fail(c, err)
			return
		}
		id, side = thread.ID, "customer"
	} else {
		var assigned bool
		if err := s.Chat.Assigned(ctx, id, claims(c).Sub, &assigned); err != nil || !assigned {
			c.Status(403)
			return
		}
	}
	raw := fmt.Sprintf("%s.%d.%d.%s", id, s.Now().Unix()+45, claims(c).Exp, side)
	mac := hmac.New(sha256.New, []byte(s.SocketKey))
	mac.Write([]byte(raw))
	c.JSON(200, gin.H{"url": s.SocketURL, "ticket": fmt.Sprintf("%s.%x", raw, mac.Sum(nil))})
}
