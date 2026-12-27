package httpapi

import (
	"encoding/csv"
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) adminReport(c *gin.Context) {
	ctx := c.Request.Context()
	days, _ := strconv.Atoi(c.Query("days"))
	if days != 7 && days != 30 && days != 90 {
		c.AbortWithStatus(400)
		return
	}
	kind := c.Query("export")
	if kind != "" && kind != "audit" && kind != "orders" {
		c.AbortWithStatus(400)
		return
	}
	if kind != "" {
		if err := s.Orders.Export(ctx, fmt.Sprintf("%s %d days", kind, days)); err != nil {
			s.fail(c, err)
			return
		}
	}
	var records [][]string
	if kind == "audit" {
		rows, err := s.Orders.Audit(ctx, days)
		if err != nil {
			s.fail(c, err)
			return
		}
		records = append([][]string{{"UTC timestamp", "Actor", "Order", "Revision", "Archived at", "Snapshot or action"}}, rows...)
	} else {
		rows, err := s.Orders.Report(ctx, days)
		if err != nil {
			s.fail(c, err)
			return
		}
		if kind == "" {
			c.JSON(200, gin.H{"orders": orEmpty(rows)})
			return
		}
		records = [][]string{{"Order", "Customer ID", "Placed UTC", "Method", "Delivered cents incl carried fees when invoiced", "Invoiced", "Archived"}}
		for _, r := range rows {
			records = append(records, []string{r.ID, r.Customer, r.Placed.UTC().String(), r.Method, strconv.Itoa(r.Amount), strconv.FormatBool(r.Invoiced), strconv.FormatBool(r.Archived)})
		}
	}
	c.Header("Content-Disposition", "attachment; filename="+kind+".csv")
	c.Header("Content-Type", "text/csv; charset=utf-8")
	if err := csv.NewWriter(c.Writer).WriteAll(records); err != nil {
		s.Log.Error("report response interrupted")
	}
}
