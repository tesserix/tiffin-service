package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/secrets"
)

const vendorKey = "stripe_vendor_key"

type stripeAccount struct {
	ID      string `json:"id"`
	Charges bool   `json:"charges_enabled"`
	Payouts bool   `json:"payouts_enabled"`
}

var errStripeKey = errors.New("Stripe could not verify this key for the configured account")

func verifyStripe(ctx context.Context, transport http.RoundTripper, expected, key string) (stripeAccount, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.stripe.com/v1/account", nil)
	if err != nil {
		return stripeAccount{}, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	client := &http.Client{Transport: transport, Timeout: 6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return stripeAccount{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return stripeAccount{}, errStripeKey
	}
	var account stripeAccount
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&account) != nil {
		return stripeAccount{}, errors.New("Stripe unavailable")
	}
	if expected == "" || account.ID != expected {
		return stripeAccount{}, errStripeKey
	}
	return account, nil
}

func (s *Server) vendorStripe(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	save := c.Request.Method == http.MethodPut
	var key string
	if save {
		var in struct {
			Key string `json:"key"`
		}
		if !bind(c, &in) {
			return
		}
		key = strings.TrimSpace(in.Key)
		if !strings.HasPrefix(key, "rk_live_") || len(key) > 256 || len(key) < 20 {
			c.JSON(400, gin.H{"error": "Use a live restricted Stripe key with read access to account details."})
			return
		}
	}
	if s.StripeID == "" || s.DevAuth {
		if save {
			c.JSON(403, gin.H{"error": "Stripe linking is only available on the configured production portal."})
			return
		}
		c.JSON(200, gin.H{"configured": false, "connected": false})
		return
	}
	if !save {
		var err error
		key, err = s.Secrets.Get(ctx, vendorKey)
		if errors.Is(err, secrets.ErrNotFound) {
			c.JSON(200, gin.H{"configured": true, "connected": false, "id": s.StripeID})
			return
		}
		if err != nil {
			s.fail(c, err)
			return
		}
	}
	account, err := verifyStripe(ctx, http.DefaultTransport, s.StripeID, key)
	if errors.Is(err, errStripeKey) {
		if save {
			c.JSON(400, gin.H{"error": errStripeKey.Error()})
			return
		}
		c.JSON(200, gin.H{"configured": true, "connected": false, "id": s.StripeID, "problem": errStripeKey.Error()})
		return
	}
	if err != nil {
		c.JSON(503, gin.H{"error": "Unable to reach Stripe. Retry verification shortly."})
		return
	}
	if save {
		if err := s.Secrets.Put(ctx, vendorKey, key); err != nil {
			s.fail(c, err)
			return
		}
	}
	c.JSON(200, gin.H{"configured": true, "connected": true, "id": account.ID, "charges_enabled": account.Charges, "payouts_enabled": account.Payouts})
}
