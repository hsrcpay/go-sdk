package hsrcpay

import (
	"testing"
	"time"
)

const meterFixture = `{
  "id": "mtr_1", "account_id": "acc_1", "event_name": "api.call", "display_name": "API calls", "aggregation": "sum",
  "value_key": "value", "customer_key": "customer_id", "status": "active",
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

func TestMetersCreate(t *testing.T) {
	m := newMockServer(t, reply{status: 201, body: okReply(mustJSON(t, meterFixture)).body})
	client, _ := newTestClient(t, m)
	meter, err := client.Meters.Create(ctx(), &MeterCreateParams{
		AccountID: String("acc_1"), EventName: "api.call", DisplayName: "API calls", Aggregation: MeterAggregationSum,
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/billing/meters", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if len(body) != 3 || body["event_name"] != "api.call" || body["aggregation"] != "sum" {
		t.Fatalf("account_id belongs in the query, defaults are left out: %v", body)
	}
	if meter.Aggregation != MeterAggregationSum || meter.Status != MeterStatusActive || meter.CustomerKey != "customer_id" {
		t.Fatalf("meter %+v", meter)
	}
}

func TestMetersCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Meters.Create(ctx(), &MeterCreateParams{EventName: "API Call", Aggregation: "avg", ValueKey: String("")})
	paymentMethodsExpectIssues(t, m, err, "event_name", "display_name", "aggregation", "value_key")
	_, err = client.Meters.Update(ctx(), "mtr_1", &MeterUpdateParams{DisplayName: String(""), Status: Ptr(MeterStatus("paused"))})
	paymentMethodsExpectIssues(t, m, err, "display_name", "status")
}

func TestMetersReadUpdateLifecycle(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, meterFixture)}, nil),
		okReply(mustJSON(t, meterFixture)),
		okReply(mustJSON(t, meterFixture)),
		okReply(mustJSON(t, meterFixture)),
		okReply(mustJSON(t, meterFixture)),
	)
	client, _ := newTestClient(t, m)

	if _, err := client.Meters.List(ctx(), &MeterListParams{Status: Ptr(MeterStatusInactive)}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/billing/meters", map[string]string{"status": "inactive"})

	if _, err := client.Meters.Get(ctx(), "mtr_1", &MeterScopeParams{AccountID: String("acc_1")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/billing/meters/mtr_1", map[string]string{"account_id": "acc_1"})

	if _, err := client.Meters.Update(ctx(), "mtr_1", &MeterUpdateParams{AccountID: String("acc_1"), DisplayName: String("Calls")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/billing/meters/mtr_1", map[string]string{"account_id": "acc_1"})
	if body := m.Last().JSON(t); len(body) != 1 || body["display_name"] != "Calls" {
		t.Fatalf("body %v", body)
	}

	if _, err := client.Meters.Deactivate(ctx(), "mtr_1", nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/billing/meters/mtr_1/deactivate", map[string]string{})
	if m.Last().Body != nil {
		t.Fatal("deactivate sends no body")
	}

	if _, err := client.Meters.Reactivate(ctx(), "mtr_1", &MeterScopeParams{AccountID: String("acc_1")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/billing/meters/mtr_1/reactivate", map[string]string{"account_id": "acc_1"})
}

func TestMetersUpdateImmutableField(t *testing.T) {
	m := newMockServer(t, reply{status: 400, body: `{"code":"immutable_field","field":"aggregation"}`})
	client, _ := newTestClient(t, m)
	_, err := client.Meters.Update(ctx(), "mtr_1", &MeterUpdateParams{Aggregation: Ptr(MeterAggregationMax)})
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.ErrorCode != "immutable_field" || apiErr.Details.(map[string]any)["field"] != "aggregation" {
		t.Fatalf("err %#v", err)
	}
	if len(m.Calls()) != 1 {
		t.Fatal("a PATCH is sent once")
	}
}

func TestMetersEventSummaries(t *testing.T) {
	m := newMockServer(t, okReply([]any{mustJSON(t, `{"window_start": "2026-01-01T00:00:00.000Z", "window_end": "2026-01-02T00:00:00.000Z", "value": "12.5"}`)}))
	client, _ := newTestClient(t, m)
	summaries, err := client.Meters.EventSummaries(ctx(), "mtr_1", &MeterEventSummariesParams{
		CustomerID:          "cus_1",
		StartTime:           time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndTime:             time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC),
		ValueGroupingWindow: Ptr(MeterValueGroupingWindowDay),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/billing/meters/mtr_1/event-summaries", map[string]string{
		"customer_id": "cus_1", "start_time": "2026-01-01T00:00:00Z", "end_time": "2026-01-08T00:00:00Z", "value_grouping_window": "day",
	})
	if summaries[0].Value != "12.5" || !summaries[0].WindowEnd.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("summaries %+v", summaries)
	}

	m2 := newMockServer(t, okReply(nil))
	client2, _ := newTestClient(t, m2)
	_, err = client2.Meters.EventSummaries(ctx(), "mtr_1", &MeterEventSummariesParams{ValueGroupingWindow: Ptr(MeterValueGroupingWindow("week"))})
	paymentMethodsExpectIssues(t, m2, err, "customer_id", "start_time", "end_time", "value_grouping_window")
}

func TestMetersListAutoPaging(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{mustJSON(t, meterFixture)}, map[string]int{"page": 2, "pages": 3, "total": 3, "limit": 1}),
		pageReply([]any{mustJSON(t, meterFixture)}, map[string]int{"page": 3, "pages": 3, "total": 3, "limit": 1}),
	)
	client, _ := newTestClient(t, m)
	count := 0
	for _, err := range client.Meters.ListAutoPaging(ctx(), &MeterListParams{PageParams: PageParams{Page: Int(2), Limit: Int(1)}}) {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	calls := m.Calls()
	if count != 2 || calls[0].Query["page"] != "2" || calls[1].Query["page"] != "3" {
		t.Fatalf("count %d, queries %v / %v", count, calls[0].Query, calls[1].Query)
	}
}

func TestMeterEventsIngest(t *testing.T) {
	items := []any{
		mustJSON(t, `{"index": 0, "id": "mev_1", "status": "accepted"}`),
		mustJSON(t, `{"index": 1, "id": null, "status": "invalid", "error": {"code": "timestamp_out_of_range", "message": "too old"}}`),
	}
	m := newMockServer(t, reply{status: 202, body: okReply(items).body})
	client, _ := newTestClient(t, m)
	ts := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	result, err := client.MeterEvents.Ingest(ctx(), &MeterEventIngestParams{
		AccountID: String("acc_1"),
		Events: []MeterEvent{
			{EventName: "api.call", Payload: map[string]any{"customer_id": "cus_1", "value": 1}, Identifier: String("req_1"), Timestamp: ts},
			{EventName: "api.call", Payload: map[string]any{"customer_id": "cus_1"}, Timestamp: ts.AddDate(-1, 0, 0)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/billing/meter-events", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	events := body["events"].([]any)
	first := events[0].(map[string]any)
	if len(body) != 1 || len(events) != 2 || first["timestamp"] != "2026-01-01T10:00:00Z" || first["identifier"] != "req_1" {
		t.Fatalf("body %v", body)
	}
	if _, sent := events[1].(map[string]any)["identifier"]; sent {
		t.Fatal("identifier is left out when nil")
	}
	if result[0].Status != MeterEventIngestStatusAccepted || result[1].ID != nil || result[1].Error.Code != "timestamp_out_of_range" {
		t.Fatalf("result %+v", result)
	}

	m.replies = []reply{{status: 202, body: okReply([]any{items[0]}).body}}
	if _, err := client.MeterEvents.Ingest(ctx(), &MeterEventIngestParams{
		Event: &MeterEvent{EventName: "api.call", Payload: map[string]any{"value": 2}, Timestamp: ts},
	}); err != nil {
		t.Fatal(err)
	}
	single := m.Last().JSON(t)
	if single["event_name"] != "api.call" || single["timestamp"] != "2026-01-01T10:00:00Z" {
		t.Fatalf("a single event is the body itself: %v", single)
	}
	if _, wrapped := single["events"]; wrapped {
		t.Fatal("a single event is not wrapped")
	}
	expectCall(t, m.Last(), "POST", "/v1/billing/meter-events", map[string]string{})
}

func TestMeterEventsIngestSingleInvalid(t *testing.T) {
	m := newMockServer(t, reply{status: 400, body: `{"code":"meter_not_found","message":"No active meter for event api.call"}`})
	client, _ := newTestClient(t, m)
	_, err := client.MeterEvents.Ingest(ctx(), &MeterEventIngestParams{
		Event: &MeterEvent{EventName: "api.call", Payload: map[string]any{}, Timestamp: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
	})
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.ErrorCode != "meter_not_found" || apiErr.Message != "No active meter for event api.call" {
		t.Fatalf("err %#v", err)
	}
}

func TestMeterEventsIngestValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.MeterEvents.Ingest(ctx(), &MeterEventIngestParams{})
	paymentMethodsExpectIssues(t, m, err, "events")
	_, err = client.MeterEvents.Ingest(ctx(), &MeterEventIngestParams{Event: &MeterEvent{}, Events: []MeterEvent{{}}})
	paymentMethodsExpectIssues(t, m, err, "")
	_, err = client.MeterEvents.Ingest(ctx(), &MeterEventIngestParams{Events: []MeterEvent{{EventName: "a", Identifier: String("")}}})
	paymentMethodsExpectIssues(t, m, err, "events.0.payload", "events.0.timestamp", "events.0.identifier")
	_, err = client.MeterEvents.Ingest(ctx(), &MeterEventIngestParams{Events: make([]MeterEvent, MeterEventMaxBatchSize+1)})
	paymentMethodsExpectIssues(t, m, err, "events")
	_, err = client.MeterEvents.Ingest(ctx(), &MeterEventIngestParams{Event: &MeterEvent{}})
	paymentMethodsExpectIssues(t, m, err, "event_name", "payload", "timestamp")
}
