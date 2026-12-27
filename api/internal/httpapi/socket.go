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
	}
	room, err := s.Chat.LiveRoom(ctx, id, claims(c).Sub, side == "staff")
	if err != nil {
		c.Status(403)
		return
	}
	s.issueTicket(c, room, side)
}

func (s *Server) orderSocket(c *gin.Context) {
	if s.SocketURL == "" || len(s.SocketKey) < 32 {
		c.Status(404)
		return
	}
	if c.GetBool(ctxAdmin) || c.GetBool("chef") || c.GetBool("driver") {
		s.issueTicket(c, "kitchen", "staff")
		return
	}
	s.issueTicket(c, "orders-"+claims(c).Sub, "customer")
}

func (s *Server) issueTicket(c *gin.Context, room, side string) {
	raw := fmt.Sprintf("%s.%d.%d.%s", room, s.Now().Unix()+45, claims(c).Exp, side)
	mac := hmac.New(sha256.New, []byte(s.SocketKey))
	mac.Write([]byte(raw))
	c.JSON(200, gin.H{"url": s.SocketURL, "ticket": fmt.Sprintf("%s.%x", raw, mac.Sum(nil))})
}
