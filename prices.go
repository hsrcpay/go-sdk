package hsrcpay

import (
	"context"
	"fmt"
	"iter"
	"net/http"
	"sort"
	"time"
	"unicode/utf8"
)

// PriceStatus is the lifecycle state of a price. Archiving is terminal.
type PriceStatus string

// Price statuses.
const (
	PriceStatusActive   PriceStatus = "active"
	PriceStatusInactive PriceStatus = "inactive"
	PriceStatusArchived PriceStatus = "archived"
)

// PriceInterval is the billing interval of a recurring price.
type PriceInterval string

// Price intervals.
const (
	PriceIntervalDay   PriceInterval = "day"
	PriceIntervalWeek  PriceInterval = "week"
	PriceIntervalMonth PriceInterval = "month"
	PriceIntervalYear  PriceInterval = "year"
)

// TaxBehavior says whether the amount includes tax.
type TaxBehavior string

// Tax behaviors.
const (
	TaxBehaviorInclude     TaxBehavior = "include"
	TaxBehaviorExclude     TaxBehavior = "exclude"
	TaxBehaviorUnspecified TaxBehavior = "unspecified"
)

// PriceBillingScheme tells per-unit prices from tiered prices.
type PriceBillingScheme string

// Price billing schemes.
const (
	PriceBillingSchemePerUnit PriceBillingScheme = "per_unit"
	PriceBillingSchemeTiered  PriceBillingScheme = "tiered"
)

// PriceTiersMode says how tiers apply. Graduated: each unit is priced by the tier it falls into. Volume: the tier
// reached by the total prices every unit.
type PriceTiersMode string

// Price tier modes.
const (
	PriceTiersModeGraduated PriceTiersMode = "graduated"
	PriceTiersModeVolume    PriceTiersMode = "volume"
)

// PriceTransformQuantityRound is the rounding of a package price's divided quantity.
type PriceTransformQuantityRound string

// Rounding directions.
const (
	PriceTransformQuantityRoundUp   PriceTransformQuantityRound = "up"
	PriceTransformQuantityRoundDown PriceTransformQuantityRound = "down"
)

// Catalog metadata limits: products and prices accept flat scalar values only.
const (
	MaxCatalogMetadataKeys        = 50
	MaxCatalogMetadataKeyLength   = 40
	MaxCatalogMetadataValueLength = 500
)

// MaxPriceLookupKeys is the most lookup keys [PriceListParams] may filter by.
const MaxPriceLookupKeys = 10

// PriceTier is one tier of a tiered price. Amounts are in minor units.
type PriceTier struct {
	// UpTo is the upper bound of the tier; nil for the last tier.
	UpTo       *int64 `json:"up_to"`
	UnitAmount *int64 `json:"unit_amount"`
	FlatAmount *int64 `json:"flat_amount"`
}

// PriceRecurring is the billing cadence of a recurring price.
type PriceRecurring struct {
	Interval        PriceInterval  `json:"interval"`
	IntervalCount   int64          `json:"interval_count"`
	UsageType       PriceUsageType `json:"usage_type"`
	TrialPeriodDays *int64         `json:"trial_period_days"`
}

// PriceCustomUnitAmount lets the payer choose the amount, in minor units.
type PriceCustomUnitAmount struct {
	Minimum *int64 `json:"minimum"`
	Maximum *int64 `json:"maximum"`
	Preset  *int64 `json:"preset"`
}

// PriceTransformQuantity bills a package price per DivideBy units.
type PriceTransformQuantity struct {
	DivideBy int64                       `json:"divide_by"`
	Round    PriceTransformQuantityRound `json:"round"`
}

// Price is a price of a product. Amounts are integers in minor units.
type Price struct {
	// Object is always "price".
	Object      string      `json:"object"`
	ID          string      `json:"id"`
	ProductID   string      `json:"product_id"`
	LookupKey   string      `json:"lookup_key"`
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	Status      PriceStatus `json:"status"`
	// Active is true when Status is active.
	Active        bool           `json:"active"`
	Type          PriceType      `json:"type"`
	Interval      *PriceInterval `json:"interval"`
	IntervalCount int64          `json:"interval_count"`
	// Recurring is nil for one-time prices.
	Recurring         *PriceRecurring         `json:"recurring"`
	Amount            int64                   `json:"amount"`
	Currency          Currency                `json:"currency"`
	TaxBehavior       TaxBehavior             `json:"tax_behavior"`
	BillingScheme     PriceBillingScheme      `json:"billing_scheme"`
	UsageType         PriceUsageType          `json:"usage_type"`
	MeterID           *string                 `json:"meter_id"`
	TiersMode         *PriceTiersMode         `json:"tiers_mode"`
	Tiers             []PriceTier             `json:"tiers"`
	CustomUnitAmount  *PriceCustomUnitAmount  `json:"custom_unit_amount"`
	TransformQuantity *PriceTransformQuantity `json:"transform_quantity"`
	TrialPeriodDays   *int64                  `json:"trial_period_days"`
	Metadata          Metadata                `json:"metadata"`
	ArchivedAt        *time.Time              `json:"archived_at"`
	CreatedAt         time.Time               `json:"created_at"`
	UpdatedAt         time.Time               `json:"updated_at"`
}

// PriceTierInput is one tier of a new tiered price. UpTo is always sent; nil marks the last tier.
type PriceTierInput struct {
	UpTo       *int64 `json:"up_to"`
	UnitAmount *int64 `json:"unit_amount,omitempty"`
	FlatAmount *int64 `json:"flat_amount,omitempty"`
}

// PriceCustomUnitAmountInput lets the payer choose the amount of a one-time price.
type PriceCustomUnitAmountInput struct {
	Minimum *int64 `json:"minimum,omitempty"`
	Maximum *int64 `json:"maximum,omitempty"`
	Preset  *int64 `json:"preset,omitempty"`
}

// PriceTransformQuantityInput bills a package price per DivideBy units.
type PriceTransformQuantityInput struct {
	DivideBy int64                       `json:"divide_by"`
	Round    PriceTransformQuantityRound `json:"round"`
}

// PriceDraft is a new price. It is used by [ProductPricesService.Create] and as DefaultPriceData of
// [ProductCreateParams]. Structural rules (tiers, intervals, custom amounts) are checked by the API.
type PriceDraft struct {
	// LookupKey is unique per account. Generated when omitted.
	LookupKey *string `json:"lookup_key,omitempty"`
	// Name is an internal nickname. Defaults to the product name.
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	// Status is active or inactive.
	Status        *PriceStatus   `json:"status,omitempty"`
	Type          PriceType      `json:"type"`
	Interval      *PriceInterval `json:"interval,omitempty"`
	IntervalCount *int64         `json:"interval_count,omitempty"`
	// Amount is in minor units: 0 for tiered or customer-chosen prices.
	Amount        *int64              `json:"amount,omitempty"`
	Currency      Currency            `json:"currency"`
	TaxBehavior   *TaxBehavior        `json:"tax_behavior,omitempty"`
	BillingScheme *PriceBillingScheme `json:"billing_scheme,omitempty"`
	UsageType     *PriceUsageType     `json:"usage_type,omitempty"`
	// MeterID is required for metered usage and refused otherwise. It must name an active meter of the account.
	MeterID   *string          `json:"meter_id,omitempty"`
	TiersMode *PriceTiersMode  `json:"tiers_mode,omitempty"`
	Tiers     []PriceTierInput `json:"tiers,omitempty"`
	// CustomUnitAmount lets the payer choose the amount (one-time prices only).
	CustomUnitAmount  *PriceCustomUnitAmountInput  `json:"custom_unit_amount,omitempty"`
	TransformQuantity *PriceTransformQuantityInput `json:"transform_quantity,omitempty"`
	TrialPeriodDays   *int64                       `json:"trial_period_days,omitempty"`
	// Metadata holds flat scalars only: up to 50 keys, keys up to 40 and string values up to 500 characters.
	Metadata Metadata `json:"metadata,omitempty"`
}

func priceCurrencyOK(v *validation, path string, value Currency) {
	v.oneOf(path, string(value), string(CurrencyUSD), string(CurrencyTRY), string(CurrencyEUR), string(CurrencyGBP))
}

func priceTypeOK(v *validation, path string, value PriceType) {
	v.oneOf(path, string(value), string(PriceTypeRecurring), string(PriceTypeOneTime))
}

func priceStatusOK(v *validation, path string, value PriceStatus) {
	v.oneOf(path, string(value), string(PriceStatusActive), string(PriceStatusInactive), string(PriceStatusArchived))
}

func priceTaxBehaviorOK(v *validation, path string, value *TaxBehavior) {
	if value != nil {
		v.oneOf(path, string(*value), string(TaxBehaviorInclude), string(TaxBehaviorExclude), string(TaxBehaviorUnspecified))
	}
}

// priceCatalogMetadata checks catalog metadata: flat scalars, at most 50 keys, keys up to 40 and string values up
// to 500 characters.
func priceCatalogMetadata(v *validation, path string, metadata Metadata) {
	if len(metadata) > MaxCatalogMetadataKeys {
		v.add(path, fmt.Sprintf("must not exceed %d keys", MaxCatalogMetadataKeys))
	}
	keys := make([]string, 0, len(metadata))
	for key := range metadata {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := metadata[key]
		if utf8.RuneCountInString(key) > MaxCatalogMetadataKeyLength {
			v.add(path+"."+key, fmt.Sprintf("key must not exceed %d characters", MaxCatalogMetadataKeyLength))
		}
		if value == nil {
			continue
		}
		if !featureScalarOK(value) {
			v.add(path+"."+key, "must be a string, a number, a bool or null")
			continue
		}
		if text, ok := value.(string); ok && utf8.RuneCountInString(text) > MaxCatalogMetadataValueLength {
			v.add(path+"."+key, fmt.Sprintf("value must not exceed %d characters", MaxCatalogMetadataValueLength))
		}
	}
}

// validateAt checks the draft with issue paths under prefix ("" or "default_price_data.").
func (d *PriceDraft) validateAt(v *validation, prefix string) {
	if d.Status != nil {
		v.oneOf(prefix+"status", string(*d.Status), string(PriceStatusActive), string(PriceStatusInactive))
	}
	v.required(prefix+"type", string(d.Type))
	priceTypeOK(v, prefix+"type", d.Type)
	if d.Interval != nil {
		v.oneOf(prefix+"interval", string(*d.Interval), string(PriceIntervalDay), string(PriceIntervalWeek), string(PriceIntervalMonth), string(PriceIntervalYear))
	}
	v.required(prefix+"currency", string(d.Currency))
	priceCurrencyOK(v, prefix+"currency", d.Currency)
	priceTaxBehaviorOK(v, prefix+"tax_behavior", d.TaxBehavior)
	if d.BillingScheme != nil {
		v.oneOf(prefix+"billing_scheme", string(*d.BillingScheme), string(PriceBillingSchemePerUnit), string(PriceBillingSchemeTiered))
	}
	if d.UsageType != nil {
		v.oneOf(prefix+"usage_type", string(*d.UsageType), string(PriceUsageTypeLicensed), string(PriceUsageTypeMetered))
	}
	if d.MeterID != nil && *d.MeterID == "" {
		v.add(prefix+"meter_id", "must not be empty")
	}
	if d.TiersMode != nil {
		v.oneOf(prefix+"tiers_mode", string(*d.TiersMode), string(PriceTiersModeGraduated), string(PriceTiersModeVolume))
	}
	if d.TransformQuantity != nil {
		v.oneOf(prefix+"transform_quantity.round", string(d.TransformQuantity.Round), string(PriceTransformQuantityRoundUp), string(PriceTransformQuantityRoundDown))
		v.required(prefix+"transform_quantity.round", string(d.TransformQuantity.Round))
	}
	priceCatalogMetadata(v, prefix+"metadata", d.Metadata)
}

// PriceCreateParams adds a price to a product.
type PriceCreateParams struct {
	PriceDraft
	// SetAsDefault defaults to true when the product has no default price yet.
	SetAsDefault *bool `json:"set_as_default,omitempty"`
}

func (p *PriceCreateParams) validate(v *validation) { p.PriceDraft.validateAt(v, "") }

// PriceUpdateParams changes bookkeeping fields. Amount, currency, type and tiers are immutable.
type PriceUpdateParams struct {
	LookupKey *string `json:"lookup_key,omitempty"`
	Name      *string `json:"name,omitempty"`
	// Description is cleared with [Null].
	Description Nullable[string] `json:"description,omitzero"`
	// TaxBehavior can only be set once.
	TaxBehavior *TaxBehavior `json:"tax_behavior,omitempty"`
	// MeterID is fixed after creation; a different value fails with 400 and ErrorCode "immutable_field".
	MeterID  Nullable[string] `json:"meter_id,omitzero"`
	Metadata Metadata         `json:"metadata,omitempty"`
}

func (p *PriceUpdateParams) validate(v *validation) {
	priceTaxBehaviorOK(v, "tax_behavior", p.TaxBehavior)
	if meterID, ok := p.MeterID.Get(); ok && meterID == "" {
		v.add("meter_id", "must not be empty")
	}
	priceCatalogMetadata(v, "metadata", p.Metadata)
}

// priceListFiltersOK checks the filters both price lists take.
func priceListFiltersOK(v *validation, status *PriceStatus, priceType *PriceType, currency *Currency) {
	if status != nil {
		priceStatusOK(v, "status", *status)
	}
	if priceType != nil {
		priceTypeOK(v, "type", *priceType)
	}
	if currency != nil {
		priceCurrencyOK(v, "currency", *currency)
	}
}

// ProductPriceListParams filters the prices of one product.
type ProductPriceListParams struct {
	PageParams
	Status   *PriceStatus `query:"status"`
	Type     *PriceType   `query:"type"`
	Currency *Currency    `query:"currency"`
}

func (p *ProductPriceListParams) validate(v *validation) {
	p.validatePage(v)
	priceListFiltersOK(v, p.Status, p.Type, p.Currency)
}

// PriceListParams filters the account-wide price list.
type PriceListParams struct {
	PageParams
	AccountID *string `query:"account_id"`
	ProductID *string `query:"product_id"`
	// LookupKeys returns only prices with one of these lookup keys, at most 10. Sent comma separated.
	LookupKeys []string     `query:"lookup_keys"`
	Status     *PriceStatus `query:"status"`
	Type       *PriceType   `query:"type"`
	Currency   *Currency    `query:"currency"`
}

func (p *PriceListParams) validate(v *validation) {
	p.validatePage(v)
	if p.ProductID != nil && *p.ProductID == "" {
		v.add("product_id", "must not be empty")
	}
	if p.LookupKeys != nil && len(p.LookupKeys) == 0 {
		v.add("lookup_keys", "must not be empty")
	}
	if len(p.LookupKeys) > MaxPriceLookupKeys {
		v.add("lookup_keys", fmt.Sprintf("must have at most %d keys", MaxPriceLookupKeys))
	}
	for i, key := range p.LookupKeys {
		if key == "" {
			v.add(indexPath("lookup_keys", i, ""), "must not be empty")
		}
	}
	priceListFiltersOK(v, p.Status, p.Type, p.Currency)
}

// priceStatusBody is the body of a status change.
type priceStatusBody struct {
	Status PriceStatus `json:"status"`
}

func (p *priceStatusBody) validate(v *validation) {
	v.required("status", string(p.Status))
	priceStatusOK(v, "status", p.Status)
}

// PricesService reads prices across the account. Manage the prices of one product with [ProductsService.Prices].
type PricesService struct{ b *backend }

func newPricesService(b *backend) *PricesService { return &PricesService{b: b} }

// List returns one page of the account's prices, newest first.
func (s *PricesService) List(ctx context.Context, params *PriceListParams, opts ...RequestOption) (*Page[Price], error) {
	return callPage[Price](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "prices"},
		query: params, params: params, label: "prices.list params",
	}, opts)
}

// ListAutoPaging iterates over every price from the page params selects, fetching pages as needed.
func (s *PricesService) ListAutoPaging(ctx context.Context, params *PriceListParams, opts ...RequestOption) iter.Seq2[Price, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Price], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Get returns a price. The price id identifies the account.
func (s *PricesService) Get(ctx context.Context, priceID string, opts ...RequestOption) (*Price, error) {
	return call[Price](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "prices", priceID}}, opts)
}

// ProductPricesService manages the prices of one product. The product id identifies the account. Deleting a price
// is reserved to the platform: archive it with UpdateStatus instead.
type ProductPricesService struct{ b *backend }

// List returns one page of the product's prices, newest first.
func (s *ProductPricesService) List(ctx context.Context, productID string, params *ProductPriceListParams, opts ...RequestOption) (*Page[Price], error) {
	return callPage[Price](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "products", productID, "prices"},
		query: params, params: params, label: "products.prices.list params",
	}, opts)
}

// ListAutoPaging iterates over every price of the product from the page params selects, fetching pages as needed.
func (s *ProductPricesService) ListAutoPaging(ctx context.Context, productID string, params *ProductPriceListParams, opts ...RequestOption) iter.Seq2[Price, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Price], error) {
		return s.List(ctx, productID, withPage(params, page), opts...)
	})
}

// Create adds a price to the product. It answers 201.
func (s *ProductPricesService) Create(ctx context.Context, productID string, params *PriceCreateParams, opts ...RequestOption) (*Price, error) {
	if params == nil {
		params = &PriceCreateParams{}
	}
	return call[Price](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "products", productID, "prices"},
		body: params, params: params, label: "products.prices.create params",
	}, opts)
}

// Get returns a price of the product. It answers 404 when the price belongs to another product.
func (s *ProductPricesService) Get(ctx context.Context, productID, priceID string, opts ...RequestOption) (*Price, error) {
	return call[Price](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "products", productID, "prices", priceID},
	}, opts)
}

// Update changes bookkeeping fields of a price. Changing MeterID fails with 400 and ErrorCode "immutable_field".
func (s *ProductPricesService) Update(ctx context.Context, productID, priceID string, params *PriceUpdateParams, opts ...RequestOption) (*Price, error) {
	if params == nil {
		params = &PriceUpdateParams{}
	}
	return call[Price](ctx, s.b, &request{
		method: http.MethodPut, segments: []string{"v1", "products", productID, "prices", priceID},
		body: params, params: params, label: "products.prices.update params",
	}, opts)
}

// UpdateStatus moves a price between active and inactive, or archives it (terminal). The default price of a
// product must stay active.
func (s *ProductPricesService) UpdateStatus(ctx context.Context, productID, priceID string, status PriceStatus, opts ...RequestOption) (*Price, error) {
	body := &priceStatusBody{Status: status}
	return call[Price](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "products", productID, "prices", priceID, "status"},
		body: body, params: body, label: "products.prices.updateStatus status",
	}, opts)
}
