package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/menu"
)

func (s *Server) portions(c *gin.Context) {
	profiles, err := s.Menu.Portions(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"profiles": orEmpty(profiles)})
}

func (s *Server) updatePortions(c *gin.Context) {
	var in struct {
		Sizes []menu.Serving `json:"sizes"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.Menu.UpdatePortions(c.Request.Context(), claims(c).Sub, c.Param("profile"), in.Sizes); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
