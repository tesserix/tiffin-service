package httpapi

import (
	"bytes"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/availability"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
)

func (s *Server) devLogin(c *gin.Context) {
	var in struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Referral string `json:"referral_code"`
	}
	if !bind(c, &in) {
		return
	}
	u, err := s.Customers.SignIn(c.Request.Context(), in.Email, in.Name, in.Referral)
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
	c.Header("Cache-Control", "public, max-age=0, s-maxage=5")
	c.JSON(http.StatusOK, gin.H{
		"timezone": cfg.Timezone, "today": today, "schedule": cfg.Schedule, "paused": cfg.PauseOrders,
		"delivery_bands": cfg.Bands, "cancellation_tiers": cfg.Tiers, "free_lead_minutes": cfg.FreeLeadMinutes,
		"loyalty": cfg.Loyalty, "payid_enabled": cfg.PayID != "", "stripe_enabled": s.Orders.StripeEnabled, "currency": "AUD",
	})
}

func (s *Server) customerMenu(c *gin.Context) {
	ctx := c.Request.Context()
	days, err := s.Menu.CustomerMenu(ctx)
	if err != nil {
		s.fail(c, err)
		return
	}
	cfg, err := s.Settings.Get(ctx)
	if err != nil {
		s.fail(c, err)
		return
	}
	dates := make([]string, len(days))
	for i, d := range days {
		dates[i] = d.Date
	}
	status, err := s.Availability.ForDays(ctx, s.Availability.Pool(), cfg, dates)
	if err != nil {
		s.fail(c, err)
		return
	}
	type openDay struct {
		menu.Day
		availability.Status
		DeliveryStart string `json:"delivery_start"`
		DeliveryEnd   string `json:"delivery_end"`
	}
	out := make([]openDay, 0, len(days))
	for _, d := range days {
		rule, _ := cfg.Rule(d.Date)
		out = append(out, openDay{Day: d, Status: status[d.Date], DeliveryStart: rule.DeliveryStart, DeliveryEnd: rule.DeliveryEnd})
	}
	c.Header("Cache-Control", "public, max-age=0, s-maxage=3")
	response := gin.H{"days": out}
	if counts, err := s.Analytics.Community(ctx, cfg.HideOrderCount); err == nil {
		response["community"] = counts
	} else {
		s.Log.Warn("community totals unavailable")
	}
	c.JSON(http.StatusOK, response)
}

func (s *Server) publicRewards(c *gin.Context) {
	rs, err := s.Loyalty.ListRewards(c.Request.Context(), true)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=0, s-maxage=5")
	c.JSON(http.StatusOK, gin.H{"rewards": rs})
}

func (s *Server) myLoyalty(c *gin.Context) {
	sum, err := s.Loyalty.Summary(c.Request.Context(), claims(c).Sub)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, struct {
		UserID string `json:"user_id"`
		loyalty.Summary
	}{claims(c).Sub, sum})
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
	c.Header("Cache-Control", "private, no-store")
	resp := gin.H{"user": u}
	if picture := claims(c).Picture; picture != "" {
		resp["picture"] = picture
	}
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
	if s.CognitoID != "" && in.RequestID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Refresh the page before placing this order."})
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
	var in struct {
		Reason *string `json:"reason"`
	}
	if c.Request.ContentLength != 0 && !bind(c, &in) {
		return
	}
	admin := c.GetBool(ctxAdmin)
	reason := ""
	if in.Reason != nil {
		reason = *in.Reason
	} else if !admin {
		// Older mobile clients send an empty object.
		reason = "Cancelled by customer"
	}
	res, err := s.Orders.CancelWithReason(c.Request.Context(), claims(c).Sub, c.Param("id"), reason, admin)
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
		Chef    int    `json:"chef_rating"`
		Public  bool   `json:"public"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.Orders.SubmitReview(c.Request.Context(), claims(c).Sub, c.Param("id"), in.ItemID, in.Rating, in.Chef, in.Comment, in.Public); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) manualOrder(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var req orders.CreateReq
	if !bind(c, &req) {
		return
	}
	if s.CognitoID != "" && req.RequestID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Refresh the page before placing this order."})
		return
	}
	o, err := s.Orders.Manual(c.Request.Context(), c.Param("id"), claims(c).Sub, req)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(201, o)
}

func (s *Server) invoice(c *gin.Context) {
	ctx := c.Request.Context()
	var data []byte
	var err error
	if c.FullPath() == "/api/v1/admin/orders/:id/invoice" {
		data, err = s.Orders.VendorInvoice(ctx, c.Param("id"))
		if err == nil {
			err = s.Orders.Export(ctx, "invoice "+c.Param("id"))
		}
	} else {
		data, err = s.Orders.Invoice(ctx, claims(c).Sub, c.Param("id"))
	}
	if err != nil {
		s.fail(c, err)
		return
	}
	if s.Archive != nil {
		// Downloads can precede the first scheduled archival run.
		id := c.Param("id")
		if err := s.Archive.Put(ctx, "orders/"+id+"/invoice.pdf", "application/pdf", bytes.NewReader(data)); err != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		link, err := s.Archive.InvoiceLink(ctx, id, time.Minute)
		if err != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		c.Header("Referrer-Policy", "no-referrer")
		c.JSON(http.StatusOK, gin.H{"url": link, "expires_in": 60})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="invoice-`+c.Param("id")+`.pdf"`)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/pdf", data)
}

func (s *Server) addressSuggestions(c *gin.Context) {
	var in struct{ Query string }
	if !bind(c, &in) {
		return
	}
	items, err := s.Customers.Suggest(c.Request.Context(), in.Query)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"suggestions": items})
}

func (s *Server) deliveryEstimate(c *gin.Context) {
	var in customers.AddressInput
	if !bind(c, &in) {
		return
	}
	a, err := s.Customers.Estimate(c.Request.Context(), in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"distance_km": a.DistanceKm, "delivery_fee_cents": a.Fee})
}

func (s *Server) locateKitchen(c *gin.Context) {
	var in customers.AddressInput
	if !bind(c, &in) {
		return
	}
	pt, err := s.Customers.Locate(c.Request.Context(), in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, pt)
}
