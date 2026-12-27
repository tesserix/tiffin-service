package orders

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/jackc/pgx/v5"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

type invoiceLine struct {
	Name              string
	Unit, Qty, Points int
}

type invoiceDay struct {
	Date, Reference string
	Delivery, Total int
	Received        bool
	Lines, Rewards  []invoiceLine
}

type snapshot struct {
	Customer, Email, Method string
	Fees                    int
	Days                    []invoiceDay
}

// Invoice reads only the caller's immutable snapshot, even for a vendor session.
func (s *Service) Invoice(ctx context.Context, customer, id string) ([]byte, error) {
	return s.invoice(ctx, customer, id, false)
}

func (s *Service) VendorInvoice(ctx context.Context, id string) ([]byte, error) {
	return s.invoice(ctx, "", id, true)
}

func (s *Service) invoice(ctx context.Context, customer, id string, vendor bool) ([]byte, error) {
	var data snapshot
	var issued time.Time
	err := s.pool.QueryRow(ctx, `select i.issued_at,i.snapshot from invoices i
		join orders o on o.id=i.order_id where o.id::text=$1 and (o.user_id::text=$2 or ($3 and md_vendor()))`, id, customer, vendor).Scan(&issued, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return data.pdf(id, issued)
}

func aud(cents int) string { return fmt.Sprintf("$%d.%02d", cents/100, cents%100) }

func (data snapshot) pdf(id string, issued time.Time) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetCreationDate(issued.UTC())
	p.SetModificationDate(issued.UTC())
	p.SetCatalogSort(true)
	p.AliasNbPages("{nb}")
	p.SetAutoPageBreak(false, 0)
	p.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	p.AddUTF8FontFromBytes("Go", "B", gobold.TTF)
	p.SetTitle("Mother's Den | Invoice MD-"+id, true)
	p.SetTextColor(27, 65, 49)
	text := func(x, y, width, size float64, style, align, value string) {
		p.SetFont("Go", style, size)
		p.SetXY(x, y)
		p.CellFormat(width, 7, value, "", 0, align, false, 0, "")
	}
	y := 0.0
	page := func() {
		p.AddPage()
		p.SetFillColor(31, 77, 58)
		p.Rect(0, 0, 210, 4, "F")
		p.RoundedRect(16, 12, 13, 13, 3, "1234", "F")
		p.SetFillColor(255, 255, 255)
		for i := range 3 {
			p.RoundedRect(19, 15+float64(i)*2.6, 7, 1.9, 0.7, "1234", "F")
		}
		p.SetDrawColor(212, 225, 218)
		p.Line(16, 35, 194, 35)
		p.Line(16, 275, 194, 275)
		text(32, 15, 100, 20, "B", "L", "Mother’s Den")
		text(120, 15, 74, 18, "B", "R", "INVOICE")
		text(16, 27, 120, 9, "", "L", "MD-"+strings.ToUpper(id))
		text(130, 27, 64, 9, "", "R", issued.UTC().Format("02 Jan 2006 • UTC"))
		text(16, 278, 130, 9, "", "L", "Mother’s Den Tiffin Service   /   mothersden.fe3dr.com")
		text(155, 278, 39, 9, "", "R", fmt.Sprintf("Page %d of {nb}", p.PageNo()))
		y = 40
	}
	table := func() {
		p.SetFillColor(232, 242, 234)
		p.RoundedRect(16, y, 178, 9, 2, "1234", "F")
		text(19, y+1, 90, 9, "B", "L", "ITEM")
		text(110, y+1, 16, 9, "B", "R", "QTY")
		text(126, y+1, 30, 9, "B", "R", "UNIT")
		text(156, y+1, 35, 9, "B", "R", "AUD")
		y += 12
	}
	room := func(h float64) {
		if y+h > 268 {
			page()
			table()
		}
	}
	wrap := func(value string, width float64) []string {
		p.SetFont("Go", "", 10)
		return p.SplitText(strings.Join(strings.Fields(value), " "), width)
	}
	page()
	text(16, y, 100, 9, "B", "L", "BILLED TO")
	y += 7
	for _, field := range []string{data.Customer, data.Email} {
		for _, line := range wrap(field, 170) {
			room(7)
			text(16, y, 178, 10, "", "L", line)
			y += 6
		}
	}
	y += 5
	table()
	row := func(name, qty, unit, amount string) {
		lines := wrap(name, 87)
		room(float64(len(lines))*7 + 1)
		for i, line := range lines {
			room(8)
			text(19, y, 90, 10, "", "L", line)
			if i == 0 {
				text(110, y, 16, 10, "", "R", qty)
				text(126, y, 30, 10, "", "R", unit)
				text(156, y, 35, 10, "", "R", amount)
			}
			y += 7
		}
	}
	total := data.Fees
	verified := data.Method == "payid" && len(data.Days) > 0
	for _, day := range data.Days {
		required := 18.0
		for _, line := range day.Lines {
			required += float64(len(wrap(line.Name, 87))) * 7
		}
		if required > 204 {
			required = 22
		}
		room(required)
		date, _ := time.Parse("2006-01-02", day.Date)
		text(19, y, 100, 10, "B", "L", date.Format("Mon, 02 Jan 2006"))
		text(120, y, 71, 9, "", "R", day.Reference)
		y += 8
		subtotal := day.Delivery
		for _, line := range day.Lines {
			subtotal += line.Unit * line.Qty
			row(line.Name, fmt.Sprint(line.Qty), aud(line.Unit), aud(line.Unit*line.Qty))
		}
		for _, line := range day.Rewards {
			row(line.Name+" (reward)", fmt.Sprint(line.Qty), fmt.Sprintf("%d pts", line.Points), "$0.00")
		}
		row("Delivery", "", "", aud(day.Delivery))
		if subtotal != day.Total {
			return nil, errors.New("invoice lines do not reconcile")
		}
		total += subtotal
		verified = verified && day.Received
		p.Line(19, y+1, 191, y+1)
		y += 4
	}
	if data.Fees > 0 {
		row("Previous cancellation fees", "", "", aud(data.Fees))
	}
	room(32)
	p.SetFillColor(31, 77, 58)
	p.RoundedRect(16, y+2, 178, 14, 2, "1234", "F")
	p.SetTextColor(255, 255, 255)
	text(19, y+5, 90, 12, "B", "L", "Total  /  AUD")
	text(111, y+5, 80, 14, "B", "R", aud(total))
	p.SetTextColor(27, 65, 49)
	method := map[string]string{"payid": "PayID", "cod": "Cash on delivery", "stripe": "Card"}[data.Method]
	if verified {
		method += "  •  Payment received"
	}
	text(16, y+20, 178, 10, "", "L", "Payment method: "+method)
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
