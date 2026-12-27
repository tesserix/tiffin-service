package httpapi

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) publicReviews(c *gin.Context) {
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 || offset > 1000000 {
		s.fail(c, errBadRequest)
		return
	}
	body, err := s.Orders.PublicReviews(c.Request.Context(), offset)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/json", body)
}

func (s *Server) replyReview(c *gin.Context) {
	var in struct {
		Message string `json:"message"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.Orders.Reply(c.Request.Context(), c.Param("id"), claims(c).Sub, in.Message); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) hideReview(c *gin.Context) {
	if err := s.Orders.HideReview(c.Request.Context(), c.Param("id")); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
