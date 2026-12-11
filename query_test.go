package hsrcpay

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"
)

func jsonMarshal(v any) (string, error) {
	raw, err := json.Marshal(v)
	return string(raw), err
}

func jsonUnmarshal(raw string, v any) error { return json.Unmarshal([]byte(raw), v) }

type queryKind string

type queryFixture struct {
	PageParams
	Account  *string     `query:"account_id"`
	Flag     *bool       `query:"flag"`
	Off      bool        `query:"off"`
	On       bool        `query:"on"`
	Count    *int64      `query:"count"`
	Kinds    []queryKind `query:"kinds"`
	Empty    []string    `query:"empty"`
	Since    *time.Time  `query:"since"`
	Name     string      `query:"name"`
	Body     string      `json:"body"`
	internal string
}

func TestEncodeQuery(t *testing.T) {
	since := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	values, err := encodeQuery(&queryFixture{
		PageParams: PageParams{Page: Int(2), Limit: Int(50)},
		Account:    String("acc_1"),
		Flag:       Bool(false),
		On:         true,
		Count:      Int64(0),
		Kinds:      []queryKind{"a", "b"},
		Since:      &since,
		Body:       "ignored",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := url.Values{
		"page": {"2"}, "limit": {"50"}, "account_id": {"acc_1"}, "on": {"true"},
		"count": {"0"}, "kinds": {"a,b"}, "since": {"2026-01-02T02:04:05Z"},
	}
	if values.Encode() != want.Encode() {
		t.Fatalf("got %s\nwant %s", values.Encode(), want.Encode())
	}

	if v, err := encodeQuery(nil); err != nil || len(v) != 0 {
		t.Fatal("nil params")
	}
	var nilParams *queryFixture
	if v, err := encodeQuery(nilParams); err != nil || len(v) != 0 {
		t.Fatal("nil pointer params")
	}
	if _, err := encodeQuery(42); err == nil {
		t.Fatal("non struct params must fail")
	}
}

func TestPaginateWalksEveryPage(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{map[string]any{"id": "c1"}, map[string]any{"id": "c2"}}, map[string]int{"page": 1, "pages": 2, "total": 3}),
		pageReply([]any{map[string]any{"id": "c3"}}, map[string]int{"page": 2, "pages": 2, "total": 3}),
	)
	client, _ := newTestClient(t, m)
	var ids []string
	for customer, err := range client.Customers.ListAutoPaging(ctx(), &CustomerListParams{PageParams: PageParams{Limit: Int(2)}}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, customer.ID)
	}
	if len(ids) != 3 || ids[2] != "c3" {
		t.Fatalf("ids %v", ids)
	}
	calls := m.Calls()
	expectCall(t, calls[0], "GET", "/v1/customers", map[string]string{"page": "1", "limit": "2"})
	expectCall(t, calls[1], "GET", "/v1/customers", map[string]string{"page": "2", "limit": "2"})
}

func TestPaginateStopsOnBreakAndError(t *testing.T) {
	m := newMockServer(t, pageReply([]any{map[string]any{"id": "c1"}, map[string]any{"id": "c2"}}, map[string]int{"pages": 5}))
	client, _ := newTestClient(t, m)
	for range client.Customers.ListAutoPaging(ctx(), nil) {
		break
	}
	if len(m.Calls()) != 1 {
		t.Fatal("break must stop fetching")
	}

	m2 := newMockServer(t, errReply(401, "bad key", nil))
	client2, _ := newTestClient(t, m2)
	count := 0
	for _, err := range client2.Customers.ListAutoPaging(ctx(), nil) {
		count++
		if !IsKind(err, ErrorKindAuthentication) {
			t.Fatalf("want auth error, got %v", err)
		}
	}
	if count != 1 {
		t.Fatal("the error is yielded once")
	}
}
