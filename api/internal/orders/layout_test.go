package orders

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestInvoiceLayout(t *testing.T) {
	doc := snapshot{Customer: "Fixture Family", Email: "family@example.test", Method: "payid", Fees: 250}
	for i := range 14 {
		day := invoiceDay{Date: time.Date(2026, 12, i+1, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), Delivery: 350, Total: 3150, Received: true}
		day.Lines = []invoiceLine{{Name: strings.Repeat("Spiced seasonal vegetable thali ", 4), Qty: 2, Unit: 1400}}
		doc.Days = append(doc.Days, day)
	}
	pdf, err := doc.pdf("4d09dcb3-bc86-4119-9819-f22b76bab49e", time.Unix(1800000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("INVOICE_FIXTURE"); path != "" {
		if err := os.WriteFile(path+".long.pdf", pdf, 0600); err != nil {
			t.Fatal(err)
		}
	}
	doc.Days[0].Total++
	if _, err := doc.pdf("invalid", time.Now()); err == nil {
		t.Fatal("inconsistent payment total accepted")
	}
}
