package media

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestInvoiceLink(t *testing.T) {
	ctx := t.Context()
	store, err := NewS3(ctx, Config{Region: "ap-south-1", Bucket: "invoice-fixture", AccessKey: "fixture", SecretKey: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	const id = "4d09dcb3-bc86-4119-9819-f22b76bab49e"
	link, err := store.InvoiceLink(ctx, id, time.Minute)
	if err != nil {
		t.Fatal("could not sign invoice")
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Path != "/orders/"+id+"/invoice.pdf" {
		t.Fatal("wrong object")
	}
	q := u.Query()
	if q.Get("X-Amz-Expires") != "60" || q.Get("X-Amz-Signature") == "" ||
		!strings.HasPrefix(q.Get("response-content-disposition"), "attachment;") ||
		q.Get("response-cache-control") != "private, no-store" {
		t.Fatal("incorrect link constraints")
	}
}
