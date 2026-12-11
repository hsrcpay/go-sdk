package hsrcpay

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"
)

// SearchCategory is what a search looks through. SearchCategoryAccountMembership and SearchCategoryAPIKey need
// permissions no API key holds, so with a secret key they answer 403.
type SearchCategory string

// Search categories.
const (
	SearchCategoryCustomer          SearchCategory = "customer"
	SearchCategoryAccount           SearchCategory = "account"
	SearchCategoryAccountMembership SearchCategory = "account_membership"
	SearchCategoryAPIKey            SearchCategory = "api_key"
	SearchCategoryPaymentProvider   SearchCategory = "payment_provider"
	SearchCategoryRoutingPlan       SearchCategory = "routing_plan"
)

// SearchHit is one search result: the fields of the matched resource plus Resource, the category it came from. The
// other fields depend on the category (a payment provider has an identifier instead of an id); read them with
// [SearchHit.Decode], for example into a [Customer] or a [PaymentProvider].
type SearchHit struct {
	// Resource is a SearchCategory value.
	Resource SearchCategory
	// Raw is the whole hit as sent.
	Raw json.RawMessage
}

// UnmarshalJSON keeps the whole hit and reads its resource.
func (h *SearchHit) UnmarshalJSON(data []byte) error {
	var head struct {
		Resource SearchCategory `json:"resource"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	h.Resource = head.Resource
	h.Raw = append(json.RawMessage(nil), data...)
	return nil
}

// MarshalJSON writes the hit as sent.
func (h SearchHit) MarshalJSON() ([]byte, error) {
	if len(h.Raw) == 0 {
		return json.Marshal(map[string]any{"resource": h.Resource})
	}
	return h.Raw, nil
}

// Decode unmarshals the hit into out, for example a *Customer.
func (h SearchHit) Decode(out any) error {
	return json.Unmarshal(h.Raw, out)
}

// SearchQueryParams is a search. AccountID is required by the API, even with an API key. Category is required by
// the SDK: without one the API runs every category, including the two closed to API keys, and the whole search
// fails with 403.
type SearchQueryParams struct {
	// Query is the text to find, at least 3 characters. It is sent as a path segment.
	Query     string         `json:"-"`
	AccountID string         `query:"account_id"`
	Category  SearchCategory `query:"category"`
}

func (p *SearchQueryParams) validate(v *validation) {
	if utf8.RuneCountInString(strings.TrimSpace(p.Query)) < 3 {
		v.add("query", "must be at least 3 characters")
	}
	v.required("account_id", p.AccountID)
	v.required("category", string(p.Category))
	v.oneOf("category", string(p.Category), string(SearchCategoryCustomer), string(SearchCategoryAccount),
		string(SearchCategoryAccountMembership), string(SearchCategoryAPIKey), string(SearchCategoryPaymentProvider),
		string(SearchCategoryRoutingPlan))
}

// SearchService searches the resources of one account.
type SearchService struct{ b *backend }

func newSearchService(b *backend) *SearchService { return &SearchService{b: b} }

// Query returns the resources of one category that match the text, as a plain list (not paginated).
func (s *SearchService) Query(ctx context.Context, params *SearchQueryParams, opts ...RequestOption) ([]SearchHit, error) {
	if params == nil {
		params = &SearchQueryParams{}
	}
	return callList[SearchHit](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "search", params.Query},
		query: params, params: params, label: "search.query params",
	}, opts)
}
