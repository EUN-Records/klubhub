package http_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/klubhub/dj/api/internal/finance"
	"github.com/klubhub/dj/api/internal/platform/config"
	apphttp "github.com/klubhub/dj/api/internal/platform/http"
	"github.com/rs/zerolog"
)

// Invalid JSON deliberately stops at each real handler's decoder, before an
// unconfigured service can run. The successful email matrix separately drives
// a real service with captured repository/delivery effects and HTTP readback.
func TestDJFinanceRegisteredRoutesOriginContract(t *testing.T) {
	noop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux := finance.NewMux(finance.NewHandler(nil), finance.NewInvoiceHandler(nil), finance.NewPaymentHandler(nil), nil, finance.NewAgreementTemplateHandler(nil), finance.NewAgreementInstanceHandler(nil), finance.NewEmailHandler(nil), finance.NewEntryHandler(nil))
	router := apphttp.NewRouter(&config.Config{CORSOrigin: "https://dj.example"}, nil, nil, zerolog.Nop(), noop, noop, noop, noop, noop, noop, noop, mux, noop, noop)
	const id = "11111111-1111-1111-1111-111111111111"
	for _, route := range []struct{ method, path string }{
		{"PUT", "billing-profile"}, {"POST", "invoices"}, {"POST", "invoices/" + id + "/payments"}, {"PUT", "payments/" + id},
		{"POST", "agreements/templates"}, {"POST", "agreements/instances"}, {"POST", "agreements/instances/" + id + "/sign"}, {"POST", "emails"}, {"POST", "entries"},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			for _, origin := range []string{"https://hostile.example", "http://dj.example", ""} {
				r := httptest.NewRequest(route.method, "http://dj.example/api/v1/finance/"+route.path, strings.NewReader("{"))
				r.Header.Set("Content-Type", "application/json")
				if origin != "" {
					r.Header.Set("Origin", origin)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, r)
				want := 400
				if origin == "https://hostile.example" {
					want = 403
				}
				if rec.Code != want {
					t.Fatalf("origin=%q status=%d want=%d body=%s", origin, rec.Code, want, rec.Body.String())
				}
				if want == 400 && !strings.Contains(rec.Body.String(), "invalid JSON") {
					t.Fatalf("did not reach real decoder: %s", rec.Body.String())
				}
			}
		})
	}
}

func TestDJRouterPreservesBodyLimitsContract(t *testing.T) {
	repo, sender := &originEmailRepo{}, &originSender{}
	router := originRouter(repo, sender)
	r := httptest.NewRequest("POST", "http://dj.example/api/v1/finance/emails", strings.NewReader(originEmailBody))
	r.Header.Set("Content-Type", "application/json")
	r.ContentLength = apphttp.MaxBodyBytes + 1
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, r)
	if rec.Code != 413 || repo.creates != 0 || sender.calls != 0 {
		t.Fatalf("outer cap status=%d created=%d sent=%d", rec.Code, repo.creates, sender.calls)
	}
	// Preserve the email handler's existing tighter 1 MiB cap and error envelope.
	body := strings.Replace(originEmailBody, "no real email", strings.Repeat("x", (1<<20)+1), 1)
	r = httptest.NewRequest("POST", "http://dj.example/api/v1/finance/emails", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, r)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "invalid JSON body") || repo.creates != 0 || sender.calls != 0 {
		t.Fatalf("inner cap status=%d body=%s", rec.Code, rec.Body.String())
	}
}

type receiptService struct {
	finance.AttachmentServiceIface
	content []byte
}

func (s *receiptService) Add(_ context.Context, _ uuid.UUID, filename string, content io.ReadSeeker) (*finance.EntryAttachment, error) {
	var err error
	s.content, err = io.ReadAll(content)
	return &finance.EntryAttachment{Filename: filename}, err
}

// Receipts are the only finance route that takes a file; the rest stay JSON-only.
func TestDJFinanceReceiptUploadPassesBoundary(t *testing.T) {
	noop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	svc := &receiptService{}
	mux := finance.NewMux(noop, noop, noop, noop, noop, noop, noop, noop).WithAttachments(finance.NewAttachmentHandler(svc))
	router := apphttp.NewRouter(&config.Config{CORSOrigin: "https://dj.example"}, nil, nil, zerolog.Nop(), noop, noop, noop, noop, noop, noop, noop, mux, noop, noop)
	const entry = "entries/11111111-1111-1111-1111-111111111111"
	for _, tc := range []struct {
		path, origin string
		want         int
	}{
		{entry + "/attachments", "http://dj.example", 201},
		{entry + "/attachments", "", 201},
		{entry + "/attachments", "https://hostile.example", 403},
		{entry + "/attachments/22222222-2222-2222-2222-222222222222", "", 415},
		{entry, "", 415},
		{"entries", "", 415},
		{"invoices", "", 415},
	} {
		t.Run(tc.path+" origin="+tc.origin, func(t *testing.T) {
			svc.content = nil
			var body bytes.Buffer
			mw := multipart.NewWriter(&body)
			part, err := mw.CreateFormFile("file", "receipt.png")
			if err != nil {
				t.Fatal(err)
			}
			_, _ = part.Write([]byte("receipt"))
			_ = mw.Close()
			r := httptest.NewRequest("POST", "http://dj.example/api/v1/finance/"+tc.path, &body)
			r.Header.Set("Content-Type", mw.FormDataContentType())
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, r)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
			if got := string(svc.content); (tc.want == 201) != (got == "receipt") {
				t.Fatalf("service received %q", got)
			}
		})
	}
}
