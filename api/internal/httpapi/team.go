package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/db"
)

func (s *Server) teamList(c *gin.Context) {
	members, err := s.Customers.Team(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"members": orEmpty(members)})
}

func (s *Server) teamEdit(c *gin.Context) {
	var in customers.Member
	if !bind(c, &in) {
		return
	}
	if err := s.Customers.SetMember(c.Request.Context(), claims(c).Sub, claims(c).Email, in); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) requireWorker(job string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		m, err := s.Customers.Member(ctx, claims(c).Email)
		if err != nil || !(m.Owner || m.Chef && job != "driver" || m.Driver && job != "chef") {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "team access required"})
			return
		}
		c.Set(ctxAdmin, m.Owner)
		c.Set("chef", m.Chef)
		c.Set("driver", m.Driver)
		if !m.Owner {
			c.Request = c.Request.WithContext(db.Fulfilment(ctx))
		}
		c.Next()
	}
}
