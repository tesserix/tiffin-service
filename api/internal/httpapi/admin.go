package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/kitchen"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

const maxPhotoBytes = 5 << 20

var photoTypes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

func (s *Server) getPhoto(c *gin.Context) {
	if s.Photos == nil || !menu.PublicPhotoKey(c.Param("key")) {
		c.Status(http.StatusNotFound)
		return
	}
	body, ct, err := s.Photos.Get(c.Request.Context(), c.Param("key"))
	if err != nil {
		s.fail(c, err)
		return
	}
	defer body.Close()
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("X-Content-Type-Options", "nosniff")
	c.DataFromReader(http.StatusOK, -1, ct, body, nil)
}

func (s *Server) adminItems(c *gin.Context) {
	items, err := s.Menu.Items(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": orEmpty(items)})
}

func (s *Server) adminCreateItem(c *gin.Context) {
	var in menu.ItemInput
	if !bind(c, &in) {
		return
	}
	in.Active = false // goes on sale only after its first image
	it, err := s.Menu.CreateItem(c.Request.Context(), in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, it)
}

func (s *Server) adminUpdateItem(c *gin.Context) {
	var in menu.ItemInput
	if !bind(c, &in) {
		return
	}
	it, err := s.Menu.UpdateItem(c.Request.Context(), c.Param("id"), in)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, it)
}

func (s *Server) adminPhoto(c *gin.Context) {
	if s.Photos == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "photo storage is not configured"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPhotoBytes+1024)
	fh, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "attach an image under 5 MB as 'file'"})
		return
	}
	f, err := fh.Open()
	if err != nil {
		s.fail(c, err)
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	ct := http.DetectContentType(head[:n])
	ext, ok := photoTypes[ct]
	if !ok || fh.Size > maxPhotoBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "photo must be a JPEG, PNG or WebP under 5 MB"})
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		s.fail(c, err)
		return
	}
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		s.fail(c, err)
		return
	}
	key := c.Param("id") + "-" + hex.EncodeToString(suffix) + ext
	if err := s.Photos.Put(c.Request.Context(), key, ct, f); err != nil {
		s.fail(c, err)
		return
	}
	if err := s.Menu.AddImage(c.Request.Context(), c.Param("id"), key); err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"photo_key": key})
}

func (s *Server) adminRemovePhoto(c *gin.Context) {
	if err := s.Menu.RemoveImage(c.Request.Context(), c.Param("id"), c.Param("key")); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminReorderPhotos(c *gin.Context) {
	var in struct {
		Keys []string `json:"keys"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.Menu.SetImages(c.Request.Context(), c.Param("id"), in.Keys); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminMenu(c *gin.Context) {
	days, err := s.Menu.OwnerMenu(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"days": orEmpty(days)})
}

func (s *Server) adminSetDay(c *gin.Context) {
	var in struct {
		ItemIDs []string `json:"item_ids"`
	}
	if !bind(c, &in) {
		return
	}
	if _, err := time.Parse("2006-01-02", c.Param("date")); err != nil {
		s.fail(c, errors.Join(errBadRequest, errors.New("date must be YYYY-MM-DD")))
		return
	}
	if err := s.Menu.SetDay(c.Request.Context(), c.Param("date"), in.ItemIDs); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) dayParam(c *gin.Context, name string) (string, bool) {
	v := c.Query(name)
	if v == "" {
		cfg, err := s.Settings.Get(c.Request.Context())
		if err == nil {
			v, _ = cfg.Today(s.Now())
		}
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": name + " must be YYYY-MM-DD"})
		return "", false
	}
	return v, true
}

func (s *Server) adminQueue(c *gin.Context) {
	day, ok := s.dayParam(c, "date")
	if !ok {
		return
	}
	cards, err := s.Kitchen.Queue(c.Request.Context(), day)
	if err != nil {
		s.fail(c, err)
		return
	}
	if !c.GetBool(ctxAdmin) {
		for i := range cards {
			cards[i].CancelReason, cards[i].HasPayIDProof = "", false
			cards[i].PhoneMasked, cards[i].PaymentReference, cards[i].PaymentMethod = "", "", ""
			cards[i].CollectCents, cards[i].CancelFeeCents, cards[i].TotalCents = 0, 0, 0
		}
	}
	c.JSON(http.StatusOK, gin.H{"date": day, "cards": cards})
}

func (s *Server) adminPrep(c *gin.Context) {
	day, ok := s.dayParam(c, "date")
	if !ok {
		return
	}
	prep, err := s.Kitchen.Prep(c.Request.Context(), day)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"date": day, "items": prep})
}

func (s *Server) adminAdvance(c *gin.Context) {
	var in struct {
		Status        string `json:"status"`
		PayIDReceived bool   `json:"payid_received"`
	}
	if !bind(c, &in) {
		return
	}
	if !c.GetBool(ctxAdmin) {
		cook := c.GetBool("chef") && in.Status == "accepted"
		drive := c.GetBool("driver") && (in.Status == "out_for_delivery" || in.Status == "delivered")
		if !cook && !drive {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
	}
	verifier := ""
	if in.PayIDReceived {
		verifier = claims(c).Sub
	}
	if err := s.Kitchen.AdvanceBy(c.Request.Context(), c.Param("id"), in.Status, verifier, claims(c).Sub); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminAnalytics(c *gin.Context) {
	to, ok := s.dayParam(c, "to")
	if !ok {
		return
	}
	from := c.Query("from")
	if from == "" {
		from, _ = settings.AddDays(to, -29)
	}
	if _, err := time.Parse("2006-01-02", from); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from must be YYYY-MM-DD"})
		return
	}
	ov, err := s.Analytics.Overview(c.Request.Context(), from, to)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, ov)
}

func (s *Server) adminCustomers(c *gin.Context) {
	rows, err := s.Analytics.Customers(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"customers": orEmpty(rows)})
}

func (s *Server) adminReviews(c *gin.Context) {
	rows, err := s.Analytics.Reviews(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"reviews": orEmpty(rows)})
}

func (s *Server) adminGetSettings(c *gin.Context) {
	cfg, err := s.Settings.Get(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, cfg)
}

func (s *Server) adminPutSettings(c *gin.Context) {
	var in settings.Config
	if !bind(c, &in) {
		return
	}
	if err := in.Validate(); err != nil {
		s.fail(c, errors.Join(errBadRequest, err))
		return
	}
	if err := s.Settings.Put(c.Request.Context(), in); err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, in)
}

func (s *Server) adminListSecrets(c *gin.Context) {
	list, err := s.Secrets.List(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"secrets": orEmpty(list)})
}

func (s *Server) adminPutSecret(c *gin.Context) {
	if strings.HasPrefix(c.Param("name"), "marketing_") {
		c.JSON(400, gin.H{"error": "Use Marketing connections."})
		return
	}
	if c.Param("name") == vendorKey || (!s.DevAuth && c.Param("name") == "stripe_secret_key") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Use Stripe account verification in Settings."})
		return
	}
	var in struct {
		Value string `json:"value"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.Secrets.Put(c.Request.Context(), c.Param("name"), in.Value); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminDayContact(c *gin.Context) {
	out, err := s.Kitchen.AssignedContact(c.Request.Context(), claims(c).Sub, c.Param("id"), c.GetBool(ctxAdmin), c.GetBool("chef"), c.GetBool("driver"))
	if errors.Is(err, kitchen.ErrNotAssigned) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "claim this job before opening the address"})
		return
	}
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

func (s *Server) adminCustomerContact(c *gin.Context) {
	out, err := s.Customers.Reveal(c.Request.Context(), claims(c).Sub, c.Param("id"))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

func (s *Server) adminSetSizes(c *gin.Context) {
	var in struct {
		Sizes []menu.SizeInput `json:"sizes"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.Menu.SetSizes(c.Request.Context(), c.Param("id"), in.Sizes); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminWork(c *gin.Context) {
	var in struct {
		Line   string `json:"line"`
		Action string `json:"action"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.Kitchen.Work(c.Request.Context(), claims(c).Sub, c.Param("id"), in.Line, in.Action); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminStatement(c *gin.Context) {
	report, err := s.Kitchen.Statement(c.Request.Context(), c.Query("period"))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", report)
}

func (s *Server) adminEntry(c *gin.Context) {
	var in kitchen.Entry
	if !bind(c, &in) {
		return
	}
	if err := s.Kitchen.Record(c.Request.Context(), claims(c).Sub, in); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminDeleteItem(c *gin.Context) {
	if err := s.Menu.DeleteItem(c.Request.Context(), c.Param("id")); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) recipes(c *gin.Context) {
	recipes, err := s.Menu.Recipes(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, gin.H{"recipes": orEmpty(recipes)})
}

func (s *Server) saveRecipe(c *gin.Context) {
	var in menu.RecipeInput
	if !bind(c, &in) {
		return
	}
	if err := s.Menu.SaveRecipe(c.Request.Context(), c.Param("id"), claims(c).Sub, in); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) myExpenses(c *gin.Context) {
	report, err := s.Kitchen.MyExpenses(c.Request.Context(), claims(c).Sub, claims(c).Email)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", report)
}

func (s *Server) submitExpense(c *gin.Context) {
	var in kitchen.Entry
	if !bind(c, &in) {
		return
	}
	if err := s.Kitchen.SubmitExpense(c.Request.Context(), claims(c).Sub, in); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) expenseInbox(c *gin.Context) {
	report, err := s.Kitchen.ExpenseInbox(c.Request.Context(), claims(c).Sub, claims(c).Email)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", report)
}
