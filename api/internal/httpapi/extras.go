package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/availability"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/pii"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

func (s *Server) adminDeliveries(c *gin.Context) {
	day, ok := s.dayParam(c, "date")
	if !ok {
		return
	}
	run, err := s.Delivery.Run(c.Request.Context(), day)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (s *Server) adminStartRun(c *gin.Context) {
	var in struct {
		Date string `json:"date"`
	}
	if !bind(c, &in) {
		return
	}
	n, err := s.Delivery.StartRun(c.Request.Context(), in.Date, claims(c).Sub)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"started": n})
}

func (s *Server) adminAvailability(c *gin.Context) {
	ctx := c.Request.Context()
	cfg, err := s.Settings.Get(ctx)
	if err != nil {
		s.fail(c, err)
		return
	}
	from := c.Query("from")
	if from == "" {
		from, _ = cfg.Today(s.Now())
	}
	n := settings.OwnerHorizonDays
	if v := c.Query("days"); v != "" {
		if n, err = strconv.Atoi(v); err != nil || n < 1 || n > settings.OwnerHorizonDays {
			s.fail(c, errors.Join(errBadRequest, fmt.Errorf("days must be 1-%d", settings.OwnerHorizonDays)))
			return
		}
	}
	days := make([]string, 0, n)
	for i := 0; i < n; i++ {
		d, err := settings.AddDays(from, i)
		if err != nil {
			s.fail(c, errors.Join(errBadRequest, err))
			return
		}
		days = append(days, d)
	}
	out, err := s.Availability.Overview(ctx, cfg, days)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"days": out})
}

func (s *Server) adminSetAvailability(c *gin.Context) {
	var in struct {
		Closed   bool   `json:"closed"`
		MaxMeals *int   `json:"max_meals"`
		Note     string `json:"note"`
	}
	if !bind(c, &in) {
		return
	}
	if len(in.Note) > 200 {
		s.fail(c, errors.Join(errBadRequest, errors.New("note is too long")))
		return
	}
	if err := s.Availability.SetOverride(c.Request.Context(), c.Param("date"), availability.Override{Closed: in.Closed, MaxMeals: in.MaxMeals, Note: in.Note}); err != nil {
		s.fail(c, errors.Join(errBadRequest, err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminRewards(c *gin.Context) {
	rs, err := s.Loyalty.ListRewards(c.Request.Context(), false)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"rewards": rs})
}

func (s *Server) adminCreateReward(c *gin.Context) {
	var in loyalty.RewardInput
	if !bind(c, &in) {
		return
	}
	r, err := s.Loyalty.CreateReward(c.Request.Context(), in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, r)
}

func (s *Server) adminUpdateReward(c *gin.Context) {
	var in loyalty.RewardInput
	if !bind(c, &in) {
		return
	}
	r, err := s.Loyalty.UpdateReward(c.Request.Context(), c.Param("id"), in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}

// adminLoyaltyLookup finds a member by loyalty id for the counter or phone; it returns a masked name and no contact details.
func (s *Server) adminLoyaltyLookup(c *gin.Context) {
	ctx := c.Request.Context()
	userID, err := s.Loyalty.FindUser(ctx, c.Param("loyaltyId"))
	if err != nil {
		s.fail(c, err)
		return
	}
	u, err := s.Customers.Get(ctx, userID)
	if err != nil {
		s.fail(c, err)
		return
	}
	sum, err := s.Loyalty.Summary(ctx, userID)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user_id": userID, "loyalty_id": sum.LoyaltyID, "name": pii.ShortName(u.Name), "balance": sum.Balance,
		"lifetime": sum.Lifetime, "tier": sum.Tier, "recent": sum.Recent})
}

func (s *Server) adminLoyaltyAdjust(c *gin.Context) {
	var in struct {
		Delta int    `json:"delta"`
		Note  string `json:"note"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.Loyalty.Adjust(c.Request.Context(), claims(c).Sub, c.Param("userId"), in.Delta, in.Note); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminFinance(c *gin.Context) {
	to, ok := s.dayParam(c, "to")
	if !ok {
		return
	}
	from := c.Query("from")
	if from == "" {
		n := 30
		if v := c.Query("days"); v != "" {
			var err error
			if n, err = strconv.Atoi(v); err != nil || n < 1 || n > 366 {
				s.fail(c, errors.Join(errBadRequest, errors.New("days must be 1-366")))
				return
			}
		}
		from, _ = settings.AddDays(to, -(n - 1))
	}
	cfg, err := s.Settings.Get(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	f, err := s.Analytics.Finance(c.Request.Context(), from, to, cfg.Loyalty.PointValueCents)
	if err != nil {
		s.fail(c, errors.Join(errBadRequest, err))
		return
	}
	c.JSON(http.StatusOK, f)
}
