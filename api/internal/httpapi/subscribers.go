package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) mealUpdates(c *gin.Context) {
	ctx, actor := c.Request.Context(), claims(c).Sub
	pool := s.Marketing.Pool
	switch c.Request.Method {
	case http.MethodGet:
		var interest string
		if err := pool.QueryRow(ctx, "select coalesce((select interest from meal_subscriptions where actor=$1),'')", actor).Scan(&interest); err != nil {
			s.fail(c, err)
			return
		}
		c.JSON(200, gin.H{"interest": interest})
		return
	case http.MethodPut:
		var in struct {
			Interest string `json:"interest"`
			Consent  bool   `json:"consent"`
		}
		if !bind(c, &in) {
			return
		}
		if !in.Consent || (in.Interest != "solo" && in.Interest != "two" && in.Interest != "student" && in.Interest != "group") {
			c.JSON(400, gin.H{"error": "Choose a meal interest and confirm email updates."})
			return
		}
		if _, err := pool.Exec(ctx, `insert into meal_subscriptions(actor,interest) values($1,$2)
			on conflict(actor) do update set interest=excluded.interest,consented_at=clock_timestamp()`, actor, in.Interest); err != nil {
			s.fail(c, err)
			return
		}
	case http.MethodDelete:
		if _, err := pool.Exec(ctx, "delete from meal_subscriptions where actor=$1", actor); err != nil {
			s.fail(c, err)
			return
		}
	}
	c.Status(204)
}

func (s *Server) subscribers(c *gin.Context) {
	var data json.RawMessage
	err := s.Marketing.Pool.QueryRow(c.Request.Context(), `select jsonb_build_object('subscribers',
		coalesce(jsonb_agg(jsonb_build_object('email',u.email,'interest',m.interest,'since',m.consented_at)
		order by m.consented_at desc),'[]')) from meal_subscriptions m join users u on u.id=m.actor`).Scan(&data)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Data(200, "application/json", data)
}
