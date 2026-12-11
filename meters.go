package hsrcpay

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"
)

// MeterAggregation is how a meter turns the events of one customer into a usage value. Fixed after creation.
type MeterAggregation string

// Meter aggregations.
const (
	MeterAggregationSum   MeterAggregation = "sum"
	MeterAggregationCount MeterAggregation = "count"
	MeterAggregationLast  MeterAggregation = "last"
	MeterAggregationMax   MeterAggregation = "max"
)

// MeterStatus says whether a meter accepts new events.
type MeterStatus string

// Meter statuses.
const (
	MeterStatusActive   MeterStatus = "active"
	MeterStatusInactive MeterStatus = "inactive"
)

// MeterValueGroupingWindow is the window of an event summary.
type MeterValueGroupingWindow string

// Meter value grouping windows.
const (
	MeterValueGroupingWindowHour MeterValueGroupingWindow = "hour"
	MeterValueGroupingWindowDay  MeterValueGroupingWindow = "day"
)

// MeterEventIngestStatus is the result of one ingested event.
type MeterEventIngestStatus string

// Meter event ingest statuses.
const (
	// MeterEventIngestStatusAccepted means the event was stored and queued for processing.
	MeterEventIngestStatusAccepted MeterEventIngestStatus = "accepted"
	// MeterEventIngestStatusDuplicate means the same Identifier is already stored for the account.
	MeterEventIngestStatusDuplicate MeterEventIngestStatus = "duplicate"
	// MeterEventIngestStatusInvalid means the event was not stored; see Error.
	MeterEventIngestStatusInvalid MeterEventIngestStatus = "invalid"
)

// MeterEventMaxBatchSize is the most events one ingest request may carry.
const MeterEventMaxBatchSize = 500

var metersEventNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*$`)

// Meter turns raw events into usage per customer. Meters are deactivated, never deleted.
type Meter struct {
	ID          string           `json:"id"`
	AccountID   string           `json:"account_id"`
	EventName   string           `json:"event_name"`
	DisplayName string           `json:"display_name"`
	Aggregation MeterAggregation `json:"aggregation"`
	// ValueKey is the payload key holding the value.
	ValueKey string `json:"value_key"`
	// CustomerKey is the payload key holding the customer.
	CustomerKey string      `json:"customer_key"`
	Status      MeterStatus `json:"status"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// MeterEventSummary is the usage of one customer in one window.
type MeterEventSummary struct {
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	// Value is decimal text in the meter's aggregation, never a float.
	Value string `json:"value"`
}

// MeterEventIngestError says why an event was not stored.
type MeterEventIngestError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// MeterEventIngestItem is the result of one event, in request order.
type MeterEventIngestItem struct {
	// Index is the position of the event in the request.
	Index int `json:"index"`
	// ID is the stored event; nil for an invalid event.
	ID     *string                `json:"id"`
	Status MeterEventIngestStatus `json:"status"`
	// Error is set for an invalid event.
	Error *MeterEventIngestError `json:"error"`
}

// MeterScopeParams names the account of a meter call. Leave it nil with an API key.
type MeterScopeParams struct {
	AccountID *string `query:"account_id"`
}

func (p *MeterScopeParams) validate(v *validation) {
	metersOptionalID(v, "account_id", p.AccountID)
}

// MeterCreateParams creates a meter.
type MeterCreateParams struct {
	// AccountID is sent as a query parameter. Leave it nil with an API key.
	AccountID *string `json:"-" query:"account_id"`
	// EventName is unique per account (409 "event_name_taken") and fixed after creation: lowercase letters, digits,
	// '_', '.' or '-', starting with a letter or digit, at most 128 characters.
	EventName   string `json:"event_name"`
	DisplayName string `json:"display_name"`
	// Aggregation is fixed after creation.
	Aggregation MeterAggregation `json:"aggregation"`
	// ValueKey is the payload key holding the value. Defaults to "value". Fixed after creation.
	ValueKey *string `json:"value_key,omitempty"`
	// CustomerKey is the payload key holding the customer. Defaults to "customer_id". Fixed after creation.
	CustomerKey *string `json:"customer_key,omitempty"`
}

func (p *MeterCreateParams) validate(v *validation) {
	metersOptionalID(v, "account_id", p.AccountID)
	v.required("event_name", p.EventName)
	if p.EventName != "" && (utf8.RuneCountInString(p.EventName) > 128 || !metersEventNamePattern.MatchString(p.EventName)) {
		v.add("event_name", "uses lowercase letters, digits, '_', '.' or '-', starts with a letter or digit, at most 128 characters")
	}
	v.required("display_name", p.DisplayName)
	v.required("aggregation", string(p.Aggregation))
	metersAggregation(v, p.Aggregation)
	metersKey(v, "value_key", p.ValueKey)
	metersKey(v, "customer_key", p.CustomerKey)
}

// MeterListParams filters the meter list.
type MeterListParams struct {
	PageParams
	AccountID *string      `query:"account_id"`
	Status    *MeterStatus `query:"status"`
}

func (p *MeterListParams) validate(v *validation) {
	p.validatePage(v)
	metersOptionalID(v, "account_id", p.AccountID)
	if p.Status != nil {
		metersStatus(v, *p.Status)
	}
}

// MeterUpdateParams changes a meter. EventName, Aggregation, ValueKey and CustomerKey are fixed after creation: they
// are accepted only with the stored value; a different value is refused with 400 and ErrorCode "immutable_field".
type MeterUpdateParams struct {
	// AccountID is sent as a query parameter. Leave it nil with an API key.
	AccountID   *string           `json:"-" query:"account_id"`
	DisplayName *string           `json:"display_name,omitempty"`
	Status      *MeterStatus      `json:"status,omitempty"`
	EventName   *string           `json:"event_name,omitempty"`
	Aggregation *MeterAggregation `json:"aggregation,omitempty"`
	ValueKey    *string           `json:"value_key,omitempty"`
	CustomerKey *string           `json:"customer_key,omitempty"`
}

func (p *MeterUpdateParams) validate(v *validation) {
	metersOptionalID(v, "account_id", p.AccountID)
	if p.DisplayName != nil && *p.DisplayName == "" {
		v.add("display_name", "must not be empty")
	}
	if p.Status != nil {
		metersStatus(v, *p.Status)
	}
	metersKey(v, "event_name", p.EventName)
	if p.Aggregation != nil {
		v.required("aggregation", string(*p.Aggregation))
		metersAggregation(v, *p.Aggregation)
	}
	metersKey(v, "value_key", p.ValueKey)
	metersKey(v, "customer_key", p.CustomerKey)
}

// MeterEventSummariesParams selects the customer and range of [MetersService.EventSummaries].
type MeterEventSummariesParams struct {
	AccountID  *string `query:"account_id"`
	CustomerID string  `query:"customer_id"`
	// StartTime is floored to the window. Sent as RFC 3339 in UTC.
	StartTime time.Time `query:"start_time"`
	// EndTime is exclusive. Sent as RFC 3339 in UTC.
	EndTime time.Time `query:"end_time"`
	// ValueGroupingWindow defaults to day.
	ValueGroupingWindow *MeterValueGroupingWindow `query:"value_grouping_window"`
}

func (p *MeterEventSummariesParams) validate(v *validation) {
	metersOptionalID(v, "account_id", p.AccountID)
	v.required("customer_id", p.CustomerID)
	if p.StartTime.IsZero() {
		v.add("start_time", "is required")
	}
	if p.EndTime.IsZero() {
		v.add("end_time", "is required")
	}
	if p.ValueGroupingWindow != nil {
		v.required("value_grouping_window", string(*p.ValueGroupingWindow))
		v.oneOf("value_grouping_window", string(*p.ValueGroupingWindow), string(MeterValueGroupingWindowHour), string(MeterValueGroupingWindowDay))
	}
}

// MeterEvent is one usage event. Payload carries the value under the meter's ValueKey and the customer under its
// CustomerKey. Events are not deduplicated unless they carry an Identifier.
type MeterEvent struct {
	// EventName is the meter's event name (1 to 128 characters).
	EventName string         `json:"event_name"`
	Payload   map[string]any `json:"payload"`
	// Identifier is a dedup key, unique per account (1 to 255 characters). A repeat is answered duplicate and not
	// stored again.
	Identifier *string `json:"identifier,omitempty"`
	// Timestamp must be within the last 35 days and at most 5 minutes in the future (checked by the API).
	Timestamp time.Time `json:"timestamp"`
}

func (e *MeterEvent) validate(v *validation, prefix string) {
	if e.EventName == "" || utf8.RuneCountInString(e.EventName) > 128 {
		v.add(prefix+"event_name", "must be 1 to 128 characters")
	}
	if e.Payload == nil {
		v.add(prefix+"payload", "is required")
	}
	if e.Identifier != nil && (*e.Identifier == "" || utf8.RuneCountInString(*e.Identifier) > 255) {
		v.add(prefix+"identifier", "must be 1 to 255 characters")
	}
	if e.Timestamp.IsZero() {
		v.add(prefix+"timestamp", "is required")
	}
}

// MeterEventIngestParams ingests usage events: set exactly one of Event (a single event, sent as the body itself)
// or Events (a batch of 1 to 500, sent under "events").
type MeterEventIngestParams struct {
	// AccountID is sent as a query parameter. Leave it nil with an API key.
	AccountID *string `json:"-" query:"account_id"`
	// Event is a single event. If it is invalid, the call fails with 400 and the event's error code instead of
	// answering with an invalid item.
	Event *MeterEvent `json:"-"`
	// Events is a batch. Each event gets its own result; invalid items do not fail the request.
	Events []MeterEvent `json:"-"`
}

// MarshalJSON writes the single event as the body, or {"events": [...]} for a batch.
func (p MeterEventIngestParams) MarshalJSON() ([]byte, error) {
	if p.Event != nil {
		return json.Marshal(p.Event)
	}
	return json.Marshal(struct {
		Events []MeterEvent `json:"events"`
	}{p.Events})
}

func (p *MeterEventIngestParams) validate(v *validation) {
	metersOptionalID(v, "account_id", p.AccountID)
	switch {
	case p.Event != nil && p.Events != nil:
		v.add("", "set either Event or Events, not both")
	case p.Event != nil:
		p.Event.validate(v, "")
	case len(p.Events) == 0:
		v.add("events", "set Event or 1 to 500 Events")
	case len(p.Events) > MeterEventMaxBatchSize:
		v.add("events", "must hold at most 500 events")
	default:
		for i := range p.Events {
			p.Events[i].validate(v, indexPath("events", i, "")+".")
		}
	}
}

func metersOptionalID(v *validation, path string, value *string) {
	if value != nil && *value == "" {
		v.add(path, "must not be empty")
	}
}

func metersKey(v *validation, path string, value *string) {
	if value != nil && (*value == "" || utf8.RuneCountInString(*value) > 128) {
		v.add(path, "must be 1 to 128 characters")
	}
}

func metersAggregation(v *validation, aggregation MeterAggregation) {
	v.oneOf("aggregation", string(aggregation), string(MeterAggregationSum), string(MeterAggregationCount), string(MeterAggregationLast), string(MeterAggregationMax))
}

func metersStatus(v *validation, status MeterStatus) {
	v.required("status", string(status))
	v.oneOf("status", string(status), string(MeterStatusActive), string(MeterStatusInactive))
}

// MetersService manages meters. Meters turn raw events into usage per customer; they are deactivated, never
// deleted.
type MetersService struct{ b *backend }

func newMetersService(b *backend) *MetersService { return &MetersService{b: b} }

// Create creates a meter. The account id is sent as a query parameter.
func (s *MetersService) Create(ctx context.Context, params *MeterCreateParams, opts ...RequestOption) (*Meter, error) {
	if params == nil {
		params = &MeterCreateParams{}
	}
	return call[Meter](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "billing", "meters"},
		query: params, body: params, params: params, label: "meters.create params",
	}, opts)
}

// List returns one page of meters.
func (s *MetersService) List(ctx context.Context, params *MeterListParams, opts ...RequestOption) (*Page[Meter], error) {
	return callPage[Meter](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "billing", "meters"},
		query: params, params: params, label: "meters.list params",
	}, opts)
}

// ListAutoPaging iterates over every meter from the page params selects, fetching pages as needed.
func (s *MetersService) ListAutoPaging(ctx context.Context, params *MeterListParams, opts ...RequestOption) iter.Seq2[Meter, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Meter], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Get returns a meter. A meter of another account answers 404. params may be nil.
func (s *MetersService) Get(ctx context.Context, meterID string, params *MeterScopeParams, opts ...RequestOption) (*Meter, error) {
	return call[Meter](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "billing", "meters", meterID},
		query: params, params: params, label: "meters.retrieve params",
	}, opts)
}

// Update changes the display name or status of a meter. The account id is sent as a query parameter.
func (s *MetersService) Update(ctx context.Context, meterID string, params *MeterUpdateParams, opts ...RequestOption) (*Meter, error) {
	if params == nil {
		params = &MeterUpdateParams{}
	}
	return call[Meter](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "billing", "meters", meterID},
		query: params, body: params, params: params, label: "meters.update params",
	}, opts)
}

// Deactivate stops the meter from accepting new events. Its rows stay. params may be nil.
func (s *MetersService) Deactivate(ctx context.Context, meterID string, params *MeterScopeParams, opts ...RequestOption) (*Meter, error) {
	return call[Meter](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "billing", "meters", meterID, "deactivate"},
		query: params, params: params, label: "meters.deactivate params",
	}, opts)
}

// Reactivate lets the meter accept events again. params may be nil.
func (s *MetersService) Reactivate(ctx context.Context, meterID string, params *MeterScopeParams, opts ...RequestOption) (*Meter, error) {
	return call[Meter](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "billing", "meters", meterID, "reactivate"},
		query: params, params: params, label: "meters.reactivate params",
	}, opts)
}

// EventSummaries returns the usage of one customer on the meter per UTC hour or UTC day, from processed buckets.
// Windows without data are omitted. A range that yields more than 1000 windows is refused by the API.
func (s *MetersService) EventSummaries(ctx context.Context, meterID string, params *MeterEventSummariesParams, opts ...RequestOption) ([]MeterEventSummary, error) {
	if params == nil {
		params = &MeterEventSummariesParams{}
	}
	return callList[MeterEventSummary](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "billing", "meters", meterID, "event-summaries"},
		query: params, params: params, label: "meters.eventSummaries params",
	}, opts)
}

// MeterEventsService ingests usage events.
type MeterEventsService struct{ b *backend }

func newMeterEventsService(b *backend) *MeterEventsService { return &MeterEventsService{b: b} }

// Ingest stores one event or a batch. A batch answers per event: accepted, duplicate or invalid. A single event
// that is invalid fails with an [*APIError] instead (400, ErrorCode is the event's error code, for example
// "timestamp_out_of_range"). The account id is sent as a query parameter.
func (s *MeterEventsService) Ingest(ctx context.Context, params *MeterEventIngestParams, opts ...RequestOption) ([]MeterEventIngestItem, error) {
	if params == nil {
		params = &MeterEventIngestParams{}
	}
	return callList[MeterEventIngestItem](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "billing", "meter-events"},
		query: params, body: params, params: params, label: "meterEvents.ingest params",
	}, opts)
}
