// Package httpapi wires the HTTP routes, auth middleware and error mapping.
package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/analytics"
	"github.com/tesserix/tiffin-service/api/internal/auth"
	"github.com/tesserix/tiffin-service/api/internal/availability"
	"github.com/tesserix/tiffin-service/api/internal/billing"
	"github.com/tesserix/tiffin-service/api/internal/chat"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/db"
	"github.com/tesserix/tiffin-service/api/internal/delivery"
	"github.com/tesserix/tiffin-service/api/internal/dispatch"
	"github.com/tesserix/tiffin-service/api/internal/kitchen"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/marketing"
	"github.com/tesserix/tiffin-service/api/internal/media"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
	"github.com/tesserix/tiffin-service/api/internal/secrets"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

type Photos interface {
	Put(ctx context.Context, key, contentType string, body io.Reader) error
	Get(ctx context.Context, key string) (io.ReadCloser, string, error)
}

type Deps struct {
	Marketing    *marketing.Service
	Publisher    *dispatch.Service
	Archive      orders.ArchiveStore
	SocketURL    string
	SocketKey    string
	Menu         *menu.Service
	Customers    *customers.Service
	Orders       *orders.Service
	Kitchen      *kitchen.Service
	Availability *availability.Service
	Loyalty      *loyalty.Service
	Delivery     *delivery.Service
	Chat         *chat.Service
	Analytics    *analytics.Service
	Secrets      *secrets.Store
	Settings     *settings.Store
	Photos       Photos
	Signer       *auth.Signer
	DevAuth      bool
	CognitoID    string
	GoogleID     string
	OriginKey    string
	StripeID     string
	Now          func() time.Time
	Log          *slog.Logger
}

type Server struct{ Deps }

const (
	ctxUser  = "user"
	ctxAdmin = "admin"
)

func New(d Deps) *gin.Engine {
	if d.Marketing != nil {
		svc := *d.Marketing
		svc.Photos = d.Photos
		d.Marketing = &svc
	}
	s := &Server{d}
	r := gin.New()
	r.Use(gin.CustomRecoveryWithWriter(io.Discard, s.onPanic), s.accessLog())

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	if s.Archive != nil {
		r.POST("/internal/archive", func(c *gin.Context) {
			var event struct {
				Job  string
				Item marketing.Job
			}
			// Lambda Web Adapter serializes a direct pass-through event context as null.
			if c.GetHeader("X-Amzn-Request-Context") != "null" || c.ShouldBindJSON(&event) != nil {
				c.AbortWithStatus(403)
				return
			}
			if s.Marketing != nil && (event.Job == "marketing-due" || event.Job == "marketing-send") {
				s.marketingTask(c, event.Job, event.Item)
				return
			}
			if event.Job == "dispatch" && s.Publisher != nil {
				ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
				defer cancel()
				accepted, acceptErr := s.Kitchen.AcceptDue(ctx)
				if acceptErr != nil {
					s.Log.Error("automatic acceptance failed")
				} else if accepted > 0 {
					s.Log.Info("deliveries automatically accepted", "count", accepted)
				}
				if err := s.Publisher.Flush(ctx, 50); err != nil {
					s.Log.Error("notification dispatch failed")
					c.Status(500)
					return
				}
				if acceptErr != nil {
					c.Status(500)
					return
				}
				c.Status(204)
				return
			}
			if event.Job != "archive" {
				c.AbortWithStatus(403)
				return
			}
			if err := s.Orders.Archive(c.Request.Context(), s.Archive); err != nil {
				s.Log.Error("archive failed")
				c.Status(500)
				return
			}
			c.Status(204)
		})
	}
	if s.OriginKey != "" {
		r.Use(func(c *gin.Context) {
			if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-Origin-Key")), []byte(s.OriginKey)) != 1 {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.Next()
		})
	}
	r.GET("/media/:key", s.getPhoto)

	v1 := r.Group("/api/v1")
	if s.Publisher != nil {
		v1.Use(s.dispatchCommitted)
	}
	v1.GET("/config", s.publicConfig)
	v1.GET("/menu", s.customerMenu)
	v1.GET("/reviews", s.publicReviews)
	v1.GET("/rewards", s.publicRewards)
	if s.DevAuth {
		v1.POST("/auth/dev", s.devLogin)
	} else if s.CognitoID != "" {
		v1.POST("/auth/mobile/start", s.mobileStart)
		v1.POST("/auth/mobile/exchange", s.mobileExchange)
		v1.GET("/auth/google", s.google)
		v1.GET("/auth/choose", s.chooseGoogle)
		v1.POST("/auth/switch", s.switchAccount)
		v1.GET("/auth/callback", s.callback)
		v1.POST("/auth/logout", func(c *gin.Context) {
			if !samePortal(c) {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			cookie(c, sessionKey, "", -1)
			c.Status(http.StatusNoContent)
		})
	}

	me := v1.Group("", s.authn())
	me.GET("/me", s.getMe)
	me.GET("/me/meal-updates", s.mealUpdates)
	me.PUT("/me/meal-updates", s.mealUpdates)
	me.DELETE("/me/meal-updates", s.mealUpdates)
	me.GET("/me/expenses", s.myExpenses)
	me.POST("/me/expenses", s.submitExpense)
	me.PUT("/me", s.putMe)
	me.POST("/me/address/suggest", s.addressSuggestions)
	me.POST("/me/address/estimate", s.deliveryEstimate)
	me.PUT("/me/address", s.putAddress)
	me.POST("/orders/quote", s.quote)
	me.POST("/orders", s.createOrder)
	me.GET("/me/loyalty", s.myLoyalty)
	me.GET("/chat", s.chatPoll)
	me.GET("/chat/socket", s.socketTicket)
	me.GET("/chat/typing", s.chatTyping)
	me.POST("/chat/typing", s.chatTyping)
	me.POST("/chat/messages", s.chatSend)
	me.POST("/chat/read", s.chatRead)
	me.GET("/orders", s.listOrders)
	me.GET("/order-socket", s.orderSocket)
	me.GET("/orders/:id/invoice", s.invoice)
	me.PUT("/order-days/:id", s.modifyDay)
	me.POST("/order-days/:id/cancel", s.cancelDay)
	me.POST("/order-days/:id/payid-proof", s.uploadProof)
	me.POST("/order-days/:id/review", s.review)

	ad := v1.Group("/admin", s.authn(), s.requireAdmin())
	ad.GET("/team", s.teamList)
	ad.PUT("/team", s.teamEdit)
	cook := v1.Group("/admin", s.authn(), s.requireWorker("chef"))
	drive := v1.Group("/admin", s.authn(), s.requireWorker("driver"))
	staff := v1.Group("/admin", s.authn(), s.requireWorker("either"))
	ad.GET("/items", s.adminItems)
	ad.POST("/items", s.adminCreateItem)
	ad.PUT("/items/:id", s.adminUpdateItem)
	ad.DELETE("/items/:id", s.adminDeleteItem)
	cook.GET("/recipes", s.recipes)
	ad.PUT("/recipes/:id", s.saveRecipe)
	ad.POST("/items/:id/photos", s.adminPhoto)
	ad.PUT("/items/:id/photos", s.adminReorderPhotos)
	ad.PUT("/items/:id/sizes", s.adminSetSizes)
	ad.DELETE("/items/:id/photos/:key", s.adminRemovePhoto)
	ad.GET("/menu", s.adminMenu)
	ad.PUT("/menu/:date", s.adminSetDay)
	staff.GET("/order-socket", s.orderSocket)
	cook.GET("/portions", s.portions)
	cook.PUT("/portions/:profile", s.updatePortions)
	cook.GET("/queue", s.adminQueue)
	cook.POST("/queue/:id/work", s.adminWork)
	s.assistantRoutes(r, ad)
	ad.GET("/marketing", s.marketingBoard)
	ad.GET("/marketing/leads", s.marketingLeads)
	ad.GET("/marketing/subscribers", s.subscribers)
	ad.POST("/marketing", s.marketingWrite)
	ad.POST("/marketing/draft", s.marketingDraft)
	ad.GET("/marketing/assets", s.marketingAssets)
	ad.POST("/marketing/photos", s.campaignPhoto)
	ad.POST("/marketing/export", s.exportPhoto)
	ad.GET("/marketing/status", s.marketingStatus)
	ad.GET("/marketing/review-group", s.reviewGroup)
	ad.PUT("/marketing/review-group", s.reviewGroup)
	ad.GET("/marketing/security", s.marketingSecurity)
	ad.POST("/marketing/security", s.marketingSecurity)
	ad.PUT("/marketing/connections/:provider", s.saveConnection)
	ad.POST("/marketing/connections/:provider/:action", s.providerConsent)
	ad.DELETE("/marketing/connections/:provider", s.providerConsent)
	ad.GET("/expenses", s.expenseInbox)
	ad.GET("/inventory", s.adminStatement)
	ad.POST("/inventory", s.adminEntry)
	ad.POST("/queue/:id/cancel", s.cancelDay)
	ad.GET("/queue/:id/payid-proof", s.viewProof)
	ad.GET("/prep", s.adminPrep)
	staff.POST("/queue/:id/status", s.adminAdvance)
	staff.POST("/queue/:id/contact", s.adminDayContact)
	ad.POST("/customers/:id/contact", s.adminCustomerContact)
	drive.GET("/deliveries", s.adminDeliveries)
	ad.POST("/deliveries/start", s.adminStartRun)
	ad.GET("/availability", s.adminAvailability)
	ad.PUT("/availability/:date", s.adminSetAvailability)
	ad.GET("/rewards", s.adminRewards)
	ad.POST("/rewards", s.adminCreateReward)
	ad.PUT("/rewards/:id", s.adminUpdateReward)
	ad.GET("/loyalty/:loyaltyId", s.adminLoyaltyLookup)
	ad.POST("/loyalty/:userId/adjust", s.adminLoyaltyAdjust)
	me.GET("/notifications", s.feed(false))
	me.POST("/notifications/read", s.seen(false))
	team := v1.Group("/admin", s.authn(), func(c *gin.Context) {
		ok, err := s.Customers.CanChat(c.Request.Context(), claims(c).Email)
		if err != nil || !ok {
			c.AbortWithStatus(http.StatusForbidden)
		}
	})
	team.GET("/notifications", s.feed(true))
	team.POST("/notifications/read", s.seen(true))
	team.POST("/chat/threads/:id/accept", s.transition(true))
	team.POST("/chat/threads/:id/end", s.transition(false))
	ad.POST("/chat/threads/:id/identity", s.adminChatIdentity)
	ad.POST("/customers/:id/orders", s.manualOrder)
	team.GET("/chat/threads", s.adminChatInbox)
	team.GET("/chat/threads/:id", s.adminChatThread)
	team.GET("/chat/threads/:id/socket", s.socketTicket)
	team.GET("/chat/threads/:id/typing", s.chatTyping)
	team.POST("/chat/threads/:id/typing", s.chatTyping)
	team.POST("/chat/threads/:id/messages", s.adminChatSend)
	team.POST("/chat/threads/:id/read", s.adminChatRead)
	ad.GET("/finance", s.adminFinance)
	ad.GET("/orders", s.adminReport)
	ad.GET("/orders/:id/invoice", s.invoice)
	ad.GET("/analytics", s.adminAnalytics)
	ad.GET("/customers", s.adminCustomers)
	ad.GET("/reviews", s.adminReviews)
	cook.POST("/reviews/:id/reply", s.replyReview)
	ad.POST("/reviews/:id/hide", s.hideReview)
	ad.POST("/settings/locate", s.locateKitchen)
	ad.GET("/settings", s.adminGetSettings)
	ad.PUT("/settings", s.adminPutSettings)
	ad.GET("/secrets", s.adminListSecrets)
	ad.GET("/stripe", s.vendorStripe)
	ad.PUT("/stripe", s.vendorStripe)
	ad.PUT("/secrets/:name", s.adminPutSecret)
	return r
}

func (s *Server) onPanic(c *gin.Context, err any) {
	s.Log.Error("panic")
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "something went wrong"})
}

func (s *Server) accessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := s.Now()
		c.Next()
		s.Log.Info("request", "status", c.Writer.Status(), "ms", s.Now().Sub(start).Milliseconds())
	}
}

func (s *Server) authn() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if s.CognitoID != "" {
			if !samePortal(c) || (strings.HasPrefix(c.FullPath(), "/api/v1/admin/") && portal(c) != vendorHost) {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			token = c.GetHeader("X-MD-Mobile")
			if token == "" {
				token, _ = c.Cookie(sessionKey)
			}
			ok = token != ""
		}
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sign in required"})
			return
		}
		claims, err := s.Signer.Verify(token)
		if err != nil || (s.CognitoID != "" && claims.Mobile != (c.GetHeader("X-MD-Mobile") != "")) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "session expired, sign in again"})
			return
		}
		c.Set(ctxUser, claims)
		if s.CognitoID != "" {
			vendor := portal(c) == vendorHost && strings.HasPrefix(c.FullPath(), "/api/v1/admin/")
			c.Request = c.Request.WithContext(db.WithActor(c.Request.Context(), claims.Sub, claims.Email, vendor))
		}
		if s.CognitoID != "" && (strings.Contains(c.FullPath(), "/chat") || strings.HasSuffix(c.FullPath(), "/notifications")) {
			if err := s.Chat.Expire(c.Request.Context(), s.Now()); err != nil {
				s.fail(c, err)
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

func (s *Server) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, err := s.Customers.IsAdmin(c.Request.Context(), claims(c).Email)
		if err != nil {
			s.fail(c, err)
			c.Abort()
			return
		}
		if !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "this account is not allowed to use the owner site"})
			return
		}
		c.Set(ctxAdmin, true)
		c.Next()
	}
}

func claims(c *gin.Context) auth.Claims { return c.MustGet(ctxUser).(auth.Claims) }

func (s *Server) fail(c *gin.Context, err error) {
	status, msg := http.StatusInternalServerError, "something went wrong"
	switch {
	case errors.Is(err, marketing.ErrGuard):
		status, msg = http.StatusTooManyRequests, err.Error()
	case errors.Is(err, marketing.ErrInput):
		status, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, marketing.ErrConflict):
		status, msg = http.StatusConflict, err.Error()
	case errors.Is(err, marketing.ErrDelivery), errors.Is(err, marketing.ErrOffline):
		status, msg = http.StatusServiceUnavailable, err.Error()
	case errors.Is(err, customers.ErrReferral):
		status, msg = http.StatusBadRequest, customers.ErrReferral.Error()
	case errors.Is(err, customers.ErrLocation):
		status, msg = http.StatusServiceUnavailable, customers.ErrLocation.Error()
	case errors.Is(err, orders.ErrNotFound), errors.Is(err, menu.ErrNotFound), errors.Is(err, customers.ErrNotFound),
		errors.Is(err, kitchen.ErrNotFound), errors.Is(err, secrets.ErrNotFound), errors.Is(err, media.ErrNotFound):
		status, msg = http.StatusNotFound, "not found"
	case errors.Is(err, availability.ErrPaused), errors.Is(err, availability.ErrClosedDay), errors.Is(err, availability.ErrCutoff),
		errors.Is(err, availability.ErrSoldOut), errors.Is(err, loyalty.ErrInsufficient):
		status, msg = http.StatusConflict, err.Error()
	case errors.Is(err, loyalty.ErrNotFound), errors.Is(err, chat.ErrNotFound):
		status, msg = http.StatusNotFound, "not found"
	case errors.Is(err, chat.ErrConflict), errors.Is(err, chat.ErrQueue):
		status, msg = http.StatusConflict, err.Error()
	case errors.Is(err, chat.ErrRateLimited):
		status, msg = http.StatusTooManyRequests, err.Error()
	case errors.Is(err, chat.ErrInvalid):
		status, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, loyalty.ErrInvalid), errors.Is(err, loyalty.ErrUnknownReward):
		status, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, orders.ErrProofClosed), errors.Is(err, menu.ErrRecipeConflict), errors.Is(err, menu.ErrComponent), errors.Is(err, menu.ErrPortionConflict), errors.Is(err, orders.ErrDeliveryChanged), errors.Is(err, customers.ErrVerifyAddress), errors.Is(err, orders.ErrRequestConflict), errors.Is(err, orders.ErrLocked), errors.Is(err, orders.ErrNotCancellable), errors.Is(err, billing.ErrTooLate),
		errors.Is(err, kitchen.ErrBadTransition), errors.Is(err, orders.ErrNotDelivered):
		status, msg = http.StatusConflict, err.Error()
	case errors.Is(err, orders.ErrInvalid), errors.Is(err, orders.ErrOutsideWindow), errors.Is(err, orders.ErrNotOnMenu),
		errors.Is(err, orders.ErrCutoff), errors.Is(err, orders.ErrProfileIncomplete), errors.Is(err, orders.ErrPaymentUnavailable),
		errors.Is(err, menu.ErrInvalid), errors.Is(err, menu.ErrTooManyImages), errors.Is(err, menu.ErrNeedsImage), errors.Is(err, menu.ErrOutsideHorizon), errors.Is(err, menu.ErrUnknownItem),
		errors.Is(err, customers.ErrInvalid), errors.Is(err, customers.ErrUnserviceable), errors.Is(err, secrets.ErrInvalid),
		errors.Is(err, kitchen.ErrSplit), errors.Is(err, kitchen.ErrSettlement), errors.Is(err, kitchen.ErrLedger), errors.Is(err, errBadRequest):
		status, msg = http.StatusBadRequest, err.Error()
	default:
		s.Log.Error("request failed")
	}
	c.JSON(status, gin.H{"error": msg})
}

var errBadRequest = errors.New("bad request")

func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request body is not valid"})
		return false
	}
	return true
}

// Dispatch after the database transaction commits. An unavailable queue
// must not turn a successful checkout into a failed response.
func (s *Server) dispatchCommitted(c *gin.Context) {
	c.Next()
	if c.Request.Method == http.MethodGet || c.Writer.Status() >= 300 {
		return
	}
	path := c.FullPath()
	if !strings.HasSuffix(path, "/messages") && !strings.HasSuffix(path, "/orders") &&
		!strings.HasSuffix(path, "/work") && !strings.HasSuffix(path, "/inventory") &&
		!strings.Contains(path, "/order-days/") && !strings.HasSuffix(path, "/status") && !strings.HasSuffix(path, "/deliveries/start") {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 900*time.Millisecond)
	defer cancel()
	if err := s.Publisher.Flush(ctx, 6); err != nil {
		s.Log.Warn("notification deferred to scheduled retry")
	}
}
