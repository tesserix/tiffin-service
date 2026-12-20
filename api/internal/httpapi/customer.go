package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
)

func (s *Server) devLogin(c *gin.Context) {
	var in struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if !bind(c, &in) {
		return
	}
	u, err := s.Customers.Upsert(c.Request.Context(), in.Email, in.Name)
	if err != nil {
		s.fail(c, err)
		return
	}
	tok, err := s.Signer.Issue(u.ID, u.Email, 12*time.Hour)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": tok, "user": u})
}

func (s *Server) publicConfig(c *gin.Context) {
	cfg, err := s.Settings.Get(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	today, _ := cfg.Today(s.Now())
	c.JSON(http.StatusOK, gin.H{
		"timezone": cfg.Timezone, "delivery_time": cfg.DeliveryTime, "today": today,
		"delivery_bands": cfg.Bands, "cancellation_tiers": cfg.Tiers, "free_lead_minutes": cfg.FreeLeadMinutes,
		"order_cutoff_minutes": cfg.OrderCutoffMinutes, "stripe_enabled": s.Orders.StripeEnabled, "currency": "AUD",
	})
}

func (s *Server) customerMenu(c *gin.Context) {
	days, err := s.Menu.CustomerMenu(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	cfg, err := s.Settings.Get(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	type openDay struct {
		menu.Day
		Open bool `json:"open"`
	}
	out := make([]openDay, 0, len(days))
	cutoff := time.Duration(cfg.OrderCutoffMinutes) * time.Minute
	for _, d := range days {
		at, err := cfg.DeliveryAt(d.Date)
		out = append(out, openDay{Day: d, Open: err == nil && at.Sub(s.Now()) >= cutoff})
	}
	c.JSON(http.StatusOK, gin.H{"days": out})
}

func orEmpty[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

func (s *Server) getMe(c *gin.Context) {
	u, err := s.Customers.Get(c.Request.Context(), claims(c).Sub)
	if err != nil {
		s.fail(c, err)
		return
	}
	resp := gin.H{"user": u}
	if addr, err := s.Customers.Address(c.Request.Context(), u.ID); err == nil {
		resp["address"] = addr
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) putMe(c *gin.Context) {
	var in struct{ Name, Phone string }
	if !bind(c, &in) {
		return
	}
	in.Phone = strings.TrimSpace(in.Phone)
	u, err := s.Customers.UpdateProfile(c.Request.Context(), claims(c).Sub, in.Name, in.Phone)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": u})
}

func (s *Server) putAddress(c *gin.Context) {
	var in customers.AddressInput
	if !bind(c, &in) {
		return
	}
	a, err := s.Customers.SetAddress(c.Request.Context(), claims(c).Sub, in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"address": a})
}

func (s *Server) quote(c *gin.Context) {
	var in orders.CreateReq
	if !bind(c, &in) {
		return
	}
	q, err := s.Orders.Quote(c.Request.Context(), claims(c).Sub, in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, q)
}

func (s *Server) createOrder(c *gin.Context) {
	var in orders.CreateReq
	if !bind(c, &in) {
		return
	}
	o, err := s.Orders.Create(c.Request.Context(), claims(c).Sub, in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, o)
}

func (s *Server) listOrders(c *gin.Context) {
	list, err := s.Orders.List(c.Request.Context(), claims(c).Sub)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"orders": orEmpty(list)})
}

func (s *Server) modifyDay(c *gin.Context) {
	var in struct {
		Lines []orders.LineReq `json:"lines"`
	}
	if !bind(c, &in) {
		return
	}
	d, err := s.Orders.ModifyDay(c.Request.Context(), claims(c).Sub, c.Param("id"), in.Lines)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

func (s *Server) cancelDay(c *gin.Context) {
	res, err := s.Orders.CancelDay(c.Request.Context(), claims(c).Sub, c.Param("id"))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) review(c *gin.Context) {
	var in struct {
		ItemID  string `json:"item_id"`
		Rating  int    `json:"rating"`
		Comment string `json:"comment"`
	}
	if !bind(c, &in) {
		return
	}
	if len(in.Comment) > 1000 {
		in.Comment = in.Comment[:1000]
	}
	if err := s.Orders.Review(c.Request.Context(), claims(c).Sub, c.Param("id"), in.ItemID, in.Rating, in.Comment); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
