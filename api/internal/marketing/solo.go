package marketing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

const (
	privateWorker = "https://lambda.ap-south-1.amazonaws.com/2015-03-31/functions/mothersden-marketing-agent/invocations"
	tokenEndpoint = "https://tesserix-platform-agents.auth.ap-south-1.amazoncognito.com/oauth2/token"
)

type privateAccess struct {
	Identity           aws.CredentialsProvider
	soloID, soloSecret string
}

func enabledModels() []string {
	var routes []string
	allowed := strings.Split(os.Getenv("MARKETING_MODELS"), ",")
	for _, name := range []string{"bedrock-chat", "vertex-chat", "mothersden-openai", "mothersden-claude"} {
		if slices.Contains(allowed, name) {
			routes = append(routes, name)
		}
	}
	return routes
}

func (c Config) Routes() []string {
	if c.Worker != privateWorker || c.DraftCost() <= 0 {
		return nil
	}
	return enabledModels()
}

func (c Config) AcceptsModel(name string) bool {
	return name == "" || slices.Contains(c.Routes(), name)
}

func (c Config) exchange(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint,
		strings.NewReader("grant_type=client_credentials&scope=agentgateway%2Finvoke"))
	if err != nil {
		return "", ErrOffline
	}
	req.SetBasicAuth(c.soloID, c.soloSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	data, err := c.execute(req, 20000)
	var grant struct {
		Token string `json:"access_token"`
		Type  string `json:"token_type"`
	}
	if err != nil || json.Unmarshal(data, &grant) != nil || !strings.EqualFold(grant.Type, "Bearer") || grant.Token == "" {
		return "", ErrOffline
	}
	return grant.Token, nil
}

// Sign exactly one synchronous invocation. A timeout may still incur model cost.
func (c Config) invoke(ctx context.Context, model string, input json.RawMessage) ([]byte, error) {
	routes := c.Routes()
	if len(routes) == 0 || !c.AcceptsModel(model) {
		return nil, ErrOffline
	}
	if model == "" {
		model = routes[0]
	}
	identity, err := c.Identity.Retrieve(ctx)
	if err != nil {
		return nil, ErrOffline
	}
	token, err := c.exchange(ctx)
	if err != nil {
		return nil, ErrOffline
	}
	body, err := json.Marshal(map[string]any{"token": token, "model": model, "input": input})
	if err != nil {
		return nil, ErrOffline
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, privateWorker, bytes.NewReader(body))
	if err != nil {
		return nil, ErrOffline
	}
	req.Header.Set("Content-Type", "application/json")
	hash := sha256.Sum256(body)
	if v4.NewSigner().SignHTTP(ctx, identity, req, hex.EncodeToString(hash[:]), "lambda", "ap-south-1", time.Now()) != nil {
		return nil, ErrOffline
	}
	return c.execute(req, 16384)
}

func (c Config) execute(req *http.Request, max int64) ([]byte, error) {
	res, err := c.client.Do(req)
	if err != nil {
		return nil, ErrOffline
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("X-Amz-Function-Error") != "" {
		return nil, ErrOffline
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || int64(len(data)) > max {
		return nil, ErrOffline
	}
	return data, nil
}
