package hsrcpay

import (
	"context"
	"net/http"
	"time"
)

// ReportType is a dataset that can be exported as CSV.
type ReportType string

// Report types.
const (
	ReportTypePayments ReportType = "payments"
	ReportTypeRefunds  ReportType = "refunds"
	ReportTypeDisputes ReportType = "disputes"
)

// reportsMaxRangeDays is the longest range a report reads.
const reportsMaxRangeDays = 366

// ReportDailyPoint is one UTC day of a currency's activity. Amounts are minor units.
type ReportDailyPoint struct {
	// Date is the UTC day, YYYY-MM-DD.
	Date           string `json:"date"`
	GrossVolume    int64  `json:"gross_volume"`
	RefundedAmount int64  `json:"refunded_amount"`
	NetVolume      int64  `json:"net_volume"`
	PaymentCount   int    `json:"payment_count"`
}

// ReportCurrencySummary is the money in one currency over the range, in minor units. NetVolume is GrossVolume minus
// RefundedAmount minus DisputeLostAmount.
type ReportCurrencySummary struct {
	Currency          Currency           `json:"currency"`
	GrossVolume       int64              `json:"gross_volume"`
	PaymentCount      int                `json:"payment_count"`
	RefundedAmount    int64              `json:"refunded_amount"`
	RefundCount       int                `json:"refund_count"`
	DisputedAmount    int64              `json:"disputed_amount"`
	DisputeCount      int                `json:"dispute_count"`
	DisputeLostAmount int64              `json:"dispute_lost_amount"`
	NetVolume         int64              `json:"net_volume"`
	Series            []ReportDailyPoint `json:"series"`
}

// PaymentsSummary is the volume, refunds and disputes per currency over whole UTC days.
type PaymentsSummary struct {
	// Start is the first UTC day of the range, YYYY-MM-DD.
	Start string `json:"start"`
	// End is the last UTC day of the range, YYYY-MM-DD.
	End        string                  `json:"end"`
	Currencies []ReportCurrencySummary `json:"currencies"`
}

// ReportExport is one dataset as CSV text.
type ReportExport struct {
	Type        ReportType `json:"type"`
	Filename    string     `json:"filename"`
	ContentType string     `json:"content_type"`
	// Content is the whole CSV document as text.
	Content  string `json:"content"`
	RowCount int    `json:"row_count"`
}

// ReportPaymentsSummaryParams selects the range of [ReportsService.PaymentsSummary]. Both ends are included, the
// range is at most 366 days.
type ReportPaymentsSummaryParams struct {
	// AccountID defaults to the account of the API key.
	AccountID *string `query:"account_id"`
	// From is the first UTC day, YYYY-MM-DD. Defaults to 30 days ending on To.
	From *string `query:"from"`
	// To is the last UTC day, YYYY-MM-DD, included. Defaults to today.
	To       *string   `query:"to"`
	Currency *Currency `query:"currency"`
}

func (p *ReportPaymentsSummaryParams) validate(v *validation) {
	reportsValidateScope(v, p.AccountID, p.From, p.To, p.Currency)
}

// ReportExportParams selects the dataset and range of [ReportsService.Export].
type ReportExportParams struct {
	// AccountID is sent as a query parameter. Defaults to the account of the API key.
	AccountID *string    `json:"-" query:"account_id"`
	Type      ReportType `json:"type"`
	// From is the first UTC day, YYYY-MM-DD. Defaults to 30 days ending on To.
	From *string `json:"from,omitempty"`
	// To is the last UTC day, YYYY-MM-DD, included. Defaults to today.
	To       *string   `json:"to,omitempty"`
	Currency *Currency `json:"currency,omitempty"`
}

func (p *ReportExportParams) validate(v *validation) {
	v.required("type", string(p.Type))
	v.oneOf("type", string(p.Type), string(ReportTypePayments), string(ReportTypeRefunds), string(ReportTypeDisputes))
	reportsValidateScope(v, p.AccountID, p.From, p.To, p.Currency)
}

func reportsValidateScope(v *validation, accountID, from, to *string, currency *Currency) {
	if accountID != nil && *accountID == "" {
		v.add("account_id", "must not be empty")
	}
	start, startOK := reportsParseDay(v, "from", from)
	end, endOK := reportsParseDay(v, "to", to)
	if startOK && endOK {
		if start.After(end) {
			v.add("from", "from must not be after to")
		} else if int(end.Sub(start).Hours()/24)+1 > reportsMaxRangeDays {
			v.add("to", "the range must not exceed 366 days")
		}
	}
	if currency != nil {
		v.oneOf("currency", string(*currency), string(CurrencyUSD), string(CurrencyTRY), string(CurrencyEUR), string(CurrencyGBP))
	}
}

func reportsParseDay(v *validation, path string, value *string) (time.Time, bool) {
	if value == nil {
		return time.Time{}, false
	}
	day, err := time.Parse(time.DateOnly, *value)
	if err != nil {
		v.add(path, "must be a date in the form YYYY-MM-DD")
		return time.Time{}, false
	}
	return day, true
}

// ReportsService reads account reports.
type ReportsService struct{ b *backend }

func newReportsService(b *backend) *ReportsService { return &ReportsService{b: b} }

// PaymentsSummary returns the collected volume, completed refunds and disputes per currency over whole UTC days,
// with a zero-filled daily series. It reads at most 366 days (400 "report_range_too_long"). params may be nil.
func (s *ReportsService) PaymentsSummary(ctx context.Context, params *ReportPaymentsSummaryParams, opts ...RequestOption) (*PaymentsSummary, error) {
	return call[PaymentsSummary](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "reports", "payments-summary"},
		query: params, params: params, label: "reports.paymentsSummary params",
	}, opts)
}

// Export returns one dataset created in the range as CSV text. Amounts are minor units, times ISO 8601 UTC. A range
// with more than 20000 rows is refused (400 "report_too_large"). The account id is a query parameter.
func (s *ReportsService) Export(ctx context.Context, params *ReportExportParams, opts ...RequestOption) (*ReportExport, error) {
	if params == nil {
		params = &ReportExportParams{}
	}
	return call[ReportExport](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "reports", "export"},
		query: params, body: params, params: params, label: "reports.export params",
	}, opts)
}
