package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"time"
)

// AddressType says what an address is used for.
type AddressType string

// Address types.
const (
	AddressTypeBilling  AddressType = "BILLING"
	AddressTypeShipping AddressType = "SHIPPING"
	AddressTypeBoth     AddressType = "BOTH"
)

// CustomerAddress is a stored address of a customer.
type CustomerAddress struct {
	ID         string      `json:"id"`
	CustomerID string      `json:"customer_id"`
	Type       AddressType `json:"type"`
	IsDefault  bool        `json:"is_default"`
	Label      *string     `json:"label"`
	Country    string      `json:"country"`
	City       *string     `json:"city"`
	State      *string     `json:"state"`
	Line1      *string     `json:"line1"`
	Line2      *string     `json:"line2"`
	Zip        *string     `json:"zip"`
	Deleted    bool        `json:"deleted"`
	DeletedAt  *time.Time  `json:"deleted_at"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

// Customer is a payer of a merchant account.
type Customer struct {
	ID        string  `json:"id"`
	AccountID string  `json:"account_id"`
	Name      *string `json:"name"`
	Email     *string `json:"email"`
	Phone     *string `json:"phone"`
	Country   *string `json:"country"`
	// ExternalReference is the merchant's own id for this customer; unique per account among live customers.
	ExternalReference *string           `json:"external_reference"`
	AlternateEmails   []string          `json:"alternate_emails"`
	IsGuest           bool              `json:"is_guest"`
	Metadata          Metadata          `json:"metadata"`
	Deleted           bool              `json:"deleted"`
	Addresses         []CustomerAddress `json:"addresses"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

// CustomerAddressInput is an address given while creating a customer.
type CustomerAddressInput struct {
	ID        *string     `json:"id,omitempty"`
	Type      AddressType `json:"type"`
	IsDefault *bool       `json:"is_default,omitempty"`
	Label     *string     `json:"label,omitempty"`
	Country   string      `json:"country"`
	City      *string     `json:"city,omitempty"`
	State     *string     `json:"state,omitempty"`
	Line1     *string     `json:"line1,omitempty"`
	Line2     *string     `json:"line2,omitempty"`
	Zip       *string     `json:"zip,omitempty"`
}

// CustomerCreateParams creates a customer.
type CustomerCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID *string `json:"-" query:"account_id"`
	Name      string  `json:"name"`
	Email     *string `json:"email,omitempty"`
	Phone     *string `json:"phone,omitempty"`
	Country   *string `json:"country,omitempty"`
	// ExternalReference is your own id for the customer.
	ExternalReference *string                `json:"external_reference,omitempty"`
	AlternateEmails   []string               `json:"alternate_emails,omitempty"`
	Metadata          Metadata               `json:"metadata,omitempty"`
	Addresses         []CustomerAddressInput `json:"addresses,omitempty"`
}

func (p *CustomerCreateParams) validate(v *validation) {
	if p.ExternalReference != nil && *p.ExternalReference == "" {
		v.add("external_reference", "must not be empty")
	}
	if p.Email != nil && !looksLikeEmail(*p.Email) {
		v.add("email", "must be an email address")
	}
	for i, address := range p.Addresses {
		v.oneOf(indexPath("addresses", i, "type"), string(address.Type), string(AddressTypeBilling), string(AddressTypeShipping), string(AddressTypeBoth))
		v.required(indexPath("addresses", i, "country"), address.Country)
	}
	v.metadata("metadata", p.Metadata)
}

// CustomerListParams filters the customer list.
type CustomerListParams struct {
	PageParams
	AccountID *string `query:"account_id"`
	// ExternalReference returns only customers with this merchant-side id.
	ExternalReference *string `query:"external_reference"`
}

func (p *CustomerListParams) validate(v *validation) {
	p.validatePage(v)
	if p.ExternalReference != nil && *p.ExternalReference == "" {
		v.add("external_reference", "must not be empty")
	}
}

// CustomerUpdateParams changes profile fields. Manage addresses with [CustomersService.Addresses].
type CustomerUpdateParams struct {
	Name     *string  `json:"name,omitempty"`
	Email    *string  `json:"email,omitempty"`
	Phone    *string  `json:"phone,omitempty"`
	Country  *string  `json:"country,omitempty"`
	Metadata Metadata `json:"metadata,omitempty"`
}

func (p *CustomerUpdateParams) validate(v *validation) {
	if p.Email != nil && !looksLikeEmail(*p.Email) {
		v.add("email", "must be an email address")
	}
	v.metadata("metadata", p.Metadata)
}

// CustomerAddressCreateParams adds an address to a customer.
type CustomerAddressCreateParams struct {
	Type      AddressType `json:"type"`
	IsDefault bool        `json:"is_default"`
	Label     *string     `json:"label,omitempty"`
	Country   string      `json:"country"`
	City      *string     `json:"city,omitempty"`
	State     *string     `json:"state,omitempty"`
	Line1     *string     `json:"line1,omitempty"`
	Line2     *string     `json:"line2,omitempty"`
	Zip       *string     `json:"zip,omitempty"`
}

func (p *CustomerAddressCreateParams) validate(v *validation) {
	v.required("type", string(p.Type))
	v.oneOf("type", string(p.Type), string(AddressTypeBilling), string(AddressTypeShipping), string(AddressTypeBoth))
	v.required("country", p.Country)
}

// CustomerAddressUpdateParams changes an address. Its type and default flag stay.
type CustomerAddressUpdateParams struct {
	Label   *string `json:"label,omitempty"`
	Country *string `json:"country,omitempty"`
	City    *string `json:"city,omitempty"`
	State   *string `json:"state,omitempty"`
	Line1   *string `json:"line1,omitempty"`
	Line2   *string `json:"line2,omitempty"`
	Zip     *string `json:"zip,omitempty"`
}

// CustomersService manages customers.
type CustomersService struct {
	b *backend
	// Addresses manages the addresses of one customer.
	Addresses *CustomerAddressesService
	// Credits moves the currency credit balances of one customer: issue, apply and adjust.
	Credits *CustomerCreditsService
	// Entitlements reads resolved entitlements and manages grants and the per-feature credit ledger.
	Entitlements *CustomerEntitlementsService
}

func newCustomersService(b *backend) *CustomersService {
	return &CustomersService{
		b:            b,
		Addresses:    &CustomerAddressesService{b: b},
		Credits:      newCustomerCreditsService(b),
		Entitlements: newCustomerEntitlementsService(b),
	}
}

// Create creates a customer.
func (s *CustomersService) Create(ctx context.Context, params *CustomerCreateParams, opts ...RequestOption) (*Customer, error) {
	if params == nil {
		params = &CustomerCreateParams{}
	}
	return call[Customer](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "customers"},
		query: params, body: params, params: params, label: "customers.create params",
	}, opts)
}

// Get returns a customer. The customer id identifies the account.
func (s *CustomersService) Get(ctx context.Context, customerID string, opts ...RequestOption) (*Customer, error) {
	return call[Customer](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "customers", customerID}}, opts)
}

// List returns one page of customers, newest first.
func (s *CustomersService) List(ctx context.Context, params *CustomerListParams, opts ...RequestOption) (*Page[Customer], error) {
	return callPage[Customer](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "customers"},
		query: params, params: params, label: "customers.list params",
	}, opts)
}

// ListAutoPaging iterates over every customer from the page params selects, fetching pages as needed.
func (s *CustomersService) ListAutoPaging(ctx context.Context, params *CustomerListParams, opts ...RequestOption) iter.Seq2[Customer, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Customer], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Update changes profile fields of a customer.
func (s *CustomersService) Update(ctx context.Context, customerID string, params *CustomerUpdateParams, opts ...RequestOption) (*Customer, error) {
	if params == nil {
		params = &CustomerUpdateParams{}
	}
	return call[Customer](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "customers", customerID},
		body: params, params: params, label: "customers.update params",
	}, opts)
}

// Delete soft-deletes a customer. It fails with 409 and ErrorCode "customer_has_active_subscriptions" while the
// customer still has a subscription.
func (s *CustomersService) Delete(ctx context.Context, customerID string, opts ...RequestOption) error {
	return callVoid(ctx, s.b, &request{method: http.MethodDelete, segments: []string{"v1", "customers", customerID}}, opts)
}

// CustomerAddressesService manages the addresses of one customer. The customer id identifies the account.
type CustomerAddressesService struct {
	b *backend
}

// Create adds an address.
func (s *CustomerAddressesService) Create(ctx context.Context, customerID string, params *CustomerAddressCreateParams, opts ...RequestOption) (*CustomerAddress, error) {
	if params == nil {
		params = &CustomerAddressCreateParams{}
	}
	return call[CustomerAddress](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "customers", customerID, "addresses"},
		body: params, params: params, label: "customers.addresses.create params",
	}, opts)
}

// Update changes an address.
func (s *CustomerAddressesService) Update(ctx context.Context, customerID, addressID string, params *CustomerAddressUpdateParams, opts ...RequestOption) (*CustomerAddress, error) {
	if params == nil {
		params = &CustomerAddressUpdateParams{}
	}
	return call[CustomerAddress](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "customers", customerID, "addresses", addressID},
		body: params, params: params, label: "customers.addresses.update params",
	}, opts)
}

// MarkPrimary makes the address the default of its type.
func (s *CustomerAddressesService) MarkPrimary(ctx context.Context, customerID, addressID string, opts ...RequestOption) (*CustomerAddress, error) {
	return call[CustomerAddress](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "customers", customerID, "addresses", addressID, "mark-primary"},
		body: struct{}{},
	}, opts)
}

// Delete removes an address.
func (s *CustomerAddressesService) Delete(ctx context.Context, customerID, addressID string, opts ...RequestOption) error {
	return callVoid(ctx, s.b, &request{
		method: http.MethodDelete, segments: []string{"v1", "customers", customerID, "addresses", addressID},
	}, opts)
}
