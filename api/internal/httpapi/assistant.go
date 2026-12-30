package httpapi

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/db"
	"github.com/tesserix/tiffin-service/api/internal/marketing"
)

const (
	issuer   = "https://" + vendorHost
	resource = issuer + "/api/v1/marketing/mcp"
	scope    = "marketing:brief"
)

func (s *Server) assistantRoutes(r *gin.Engine, ad *gin.RouterGroup) {
	ad.POST("/marketing/consent", s.assistantConsent)
	ad.POST("/marketing/disconnect", func(c *gin.Context) {
		var in marketing.Consent
		if !connectorJSON(c, &in, 16384) {
			return
		}
		if err := s.Marketing.Disconnect(c.Request.Context(), marketingActor(c), in.Client); err != nil {
			s.fail(c, err)
			return
		}
		c.Status(204)
	})
	public := r.Group("", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		if portal(c) != vendorHost || s.Marketing == nil {
			c.AbortWithStatus(404)
			return
		}
		c.Next()
	})
	public.GET("/.well-known/oauth-protected-resource/api/v1/marketing/mcp", func(c *gin.Context) {
		c.JSON(200, gin.H{"resource": resource, "authorization_servers": []string{issuer}, "scopes_supported": []string{scope}})
	})
	public.GET("/.well-known/oauth-authorization-server", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"registration_endpoint": issuer + "/api/v1/marketing/register", "authorization_response_iss_parameter_supported": true,
			"issuer": issuer, "authorization_endpoint": issuer + "/api/v1/marketing/authorize",
			"token_endpoint": issuer + "/api/v1/marketing/token", "response_types_supported": []string{"code"},
			"grant_types_supported": []string{"authorization_code"}, "code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"}, "scopes_supported": []string{scope},
		})
	})
	public.POST("/api/v1/marketing/register", s.registerAssistant)
	public.GET("/api/v1/marketing/authorize", func(c *gin.Context) {
		q, err := url.ParseQuery(c.Request.URL.RawQuery)
		if err != nil || !singleValues(q) {
			c.JSON(400, gin.H{"error": "invalid_request"})
			return
		}
		svc, err := s.Marketing.Configured(db.MarketingClients(c.Request.Context()), s.Secrets, "claude", "chatgpt")
		if err != nil {
			s.fail(c, err)
			return
		}
		req := marketing.Consent{Client: q.Get("client_id"), Redirect: q.Get("redirect_uri"), Challenge: q.Get("code_challenge")}
		if q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("resource") != resource ||
			q.Get("scope") != scope || q.Get("state") == "" || len(q.Get("state")) > 1024 || !svc.Allowed(req) {
			c.JSON(400, gin.H{"error": "invalid_request"})
			return
		}
		c.Redirect(302, issuer+"/admin/marketing#"+url.Values{"client_id": {req.Client}, "redirect_uri": {req.Redirect},
			"code_challenge": {req.Challenge}, "state": {q.Get("state")}}.Encode())
	})
	public.POST("/api/v1/marketing/token", func(c *gin.Context) {
		body, ok := connectorBody(c, "application/x-www-form-urlencoded", 16384)
		if !ok {
			return
		}
		form, err := url.ParseQuery(string(body))
		if err != nil || !singleValues(form) || c.Request.URL.RawQuery != "" || form.Get("grant_type") != "authorization_code" || form.Get("resource") != resource {
			c.JSON(400, gin.H{"error": "invalid_request"})
			return
		}
		svc, err := s.Marketing.Configured(db.MarketingClients(c.Request.Context()), s.Secrets, "claude", "chatgpt")
		if err != nil {
			s.fail(c, err)
			return
		}
		token, err := svc.Exchange(c.Request.Context(), form.Get("client_id"), form.Get("redirect_uri"), form.Get("code"), form.Get("code_verifier"))
		if err != nil {
			c.JSON(400, gin.H{"error": "invalid_grant"})
			return
		}
		c.JSON(200, gin.H{"access_token": token, "token_type": "Bearer", "scope": scope, "expires_in": 28800})
	})
	public.POST("/api/v1/marketing/mcp", s.assistantCall)
	public.GET("/api/v1/marketing/mcp", func(c *gin.Context) { c.Status(405) })
}

// Return only pre-registered public clients. Never persist arbitrary callback URLs.
func (s *Server) registerAssistant(c *gin.Context) {
	var in struct {
		Redirects []string `json:"redirect_uris"`
		Method    string   `json:"token_endpoint_auth_method"`
	}
	if !connectorJSON(c, &in, 16384) {
		return
	}
	svc, err := s.Marketing.Configured(db.MarketingClients(c.Request.Context()), s.Secrets, "claude", "chatgpt")
	if err != nil {
		s.fail(c, err)
		return
	}
	if len(in.Redirects) == 1 && in.Method == "none" {
		for _, id := range []string{"claude", "chatgpt"} {
			if svc.Registered(id, in.Redirects[0]) {
				c.JSON(201, gin.H{"client_id": id, "redirect_uris": in.Redirects, "token_endpoint_auth_method": "none",
					"grant_types": []string{"authorization_code"}, "response_types": []string{"code"}, "scope": scope})
				return
			}
		}
	}
	c.JSON(400, gin.H{"error": "invalid_client_metadata"})
}

func (s *Server) assistantConsent(c *gin.Context) {
	var in struct {
		marketing.Consent
		State string `json:"state"`
	}
	if !connectorJSON(c, &in, 16384) {
		return
	}
	if in.State == "" || len(in.State) > 1024 || c.GetHeader("X-MD-Mobile") != "" {
		c.AbortWithStatus(400)
		return
	}
	svc, err := s.Marketing.Configured(c.Request.Context(), s.Secrets, "claude", "chatgpt")
	if err != nil {
		s.fail(c, err)
		return
	}
	code, err := svc.Consent(c.Request.Context(), marketingActor(c), in.Consent)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"redirect": in.Redirect + "?" + url.Values{"code": {code}, "state": {in.State}, "iss": {issuer}}.Encode()})
}

func (s *Server) assistantCall(c *gin.Context) {
	if c.GetHeader("Origin") != "" && c.GetHeader("Origin") != issuer {
		c.AbortWithStatus(403)
		return
	}
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || len(token) != 52 || len(c.Request.Header.Values("Authorization")) != 1 {
		c.Header("WWW-Authenticate", `Bearer resource_metadata="`+issuer+`/.well-known/oauth-protected-resource/api/v1/marketing/mcp", scope="`+scope+`"`)
		c.AbortWithStatus(401)
		return
	}
	var call struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  struct {
			Name      string                     `json:"name"`
			Arguments map[string]json.RawMessage `json:"arguments"`
		} `json:"params"`
	}
	if !connectorJSON(c, &call, 16384) {
		return
	}
	ctx := c.Request.Context()
	svc, err := s.Marketing.Configured(db.MarketingClients(ctx), s.Secrets, "claude", "chatgpt")
	if err != nil {
		s.fail(c, err)
		return
	}
	who, client, err := svc.Principal(ctx, token)
	if err != nil {
		c.Header("WWW-Authenticate", `Bearer resource_metadata="`+issuer+`/.well-known/oauth-protected-resource/api/v1/marketing/mcp", scope="`+scope+`"`)
		c.AbortWithStatus(401)
		return
	}
	if call.JSONRPC != "2.0" || len(call.ID) == 0 {
		c.Status(202)
		return
	}
	reply := gin.H{"jsonrpc": "2.0", "id": call.ID}
	switch call.Method {
	case "initialize":
		reply["result"] = gin.H{"protocolVersion": "2025-06-18", "capabilities": gin.H{"tools": gin.H{}},
			"serverInfo": gin.H{"name": "mothersden-marketing", "version": "1.0.0"}}
	case "ping":
		reply["result"] = gin.H{}
	case "tools/list":
		tools := []gin.H{{
			"name": "submit_campaign_brief", "description": "Idea only. Never use to bypass a missing photo. Send one marketing idea for Mother’s Den owners to review. No publication. Exclude private customer information.",
			"inputSchema": gin.H{"type": "object", "additionalProperties": false, "required": []string{"brief", "channel"},
				"properties": gin.H{"brief": gin.H{"type": "string", "maxLength": 1000, "minLength": 1}, "channel": gin.H{"type": "string", "enum": []string{"facebook", "whatsapp"}}}},
		}, campaignDraftTool("submit_campaign_draft"), campaignDraftTool(libraryTool)}
		if client == "chatgpt" {
			tools = append(tools, campaignDraftTool(photoTool))
		}
		reply["result"] = gin.H{"tools": tools}
	case "tools/call":
		args, valid := parseCampaignArgs(call.Params.Name, client, call.Params.Arguments)
		brief, channel := args.Brief, args.Channel
		if !valid {
			if call.Params.Name == photoTool || call.Params.Name == libraryTool || (call.Params.Name == "submit_campaign_draft" && call.Params.Arguments["photo"] != nil) {
				reply["result"] = revisionRequest("Provide a finished caption, brief, channel and a supported attachment or marketing library file ID. Sandbox paths cannot transfer. Do not submit a text-only fallback.")
				break
			}
			reply["error"] = gin.H{"code": -32602, "message": "Invalid tool or brief"}
			break
		}
		ctx = db.WithActor(ctx, who.ID, who.Email, true)
		providers := []string{"agent"}
		if args.DriveID != "" {
			providers = append(providers, "drive")
		}
		svc, err = svc.Configured(ctx, s.Secrets, providers...)
		if err != nil {
			s.fail(c, err)
			return
		}
		cost := svc.DraftCost()
		dedupe := strings.TrimSpace(brief)
		if args.Caption != "" {
			dedupe += "\n" + strings.TrimSpace(args.Caption)
			if args.DriveID != "" {
				dedupe += "\nlibrary " + args.DriveID
			} else if args.Photo.ID != "" {
				dedupe += "\nwith photo"
			}
		}
		lease, err := svc.Reserve(ctx, who, client, token, channel, dedupe, cost)
		if err != nil {
			reply["error"] = gin.H{"code": -32000, "message": "Brief blocked. Check marketing security, duplicate submissions and connection limits."}
			break
		}
		if cost > 0 {
			defer svc.Release(ctx, who, lease)
		}
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			s.fail(c, err)
			return
		}
		id[6], id[8] = id[6]&15|64, id[8]&63|128
		in := marketing.Input{ID: fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), Action: "save", Brief: brief, Channel: channel}
		message := "Brief saved for owner review. Nothing was published."
		if args.Caption != "" {
			if feedback := s.reviewFinishedDraft(c, svc, args, &in); feedback != nil {
				reply["result"] = feedback
				break
			}
			message = "Draft saved for owner review. No photo attached. Attach it privately in Admin if needed. Nothing published."
			if args.DriveID != "" {
				message = "Draft saved with the selected library photo for owner review. No Drive changes or publication."
			} else if in.Image != "" {
				message = "Draft saved with private photo for owner review. Nothing published or uploaded to Drive."
			}
		} else if cost > 0 {
			days, err := s.Menu.CustomerMenu(ctx)
			if err != nil {
				s.fail(c, err)
				return
			}
			d, err := svc.Draft(ctx, in, days)
			if err != nil {
				reply["error"] = gin.H{"code": -32000, "message": "Draft unavailable. No campaign saved."}
				break
			}
			in.Review = d.Review
			if !d.Held {
				in.Copy = d.Copy
			}
		}
		if err := svc.Act(ctx, who, in, client); err != nil {
			reply["error"] = gin.H{"code": -32603, "message": "Could not submit. Check the owner workspace."}
			break
		}
		reply["result"] = gin.H{"content": []gin.H{{"type": "text", "text": message}}}
	default:
		reply["error"] = gin.H{"code": -32601, "message": "Method not found"}
	}
	c.JSON(200, reply)
}
