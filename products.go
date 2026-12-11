package hsrcpay

import (
	"context"
	"fmt"
	"iter"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// ProductStatus is the lifecycle state of a product. Archiving is terminal.
type ProductStatus string

// Product statuses.
const (
	ProductStatusActive   ProductStatus = "active"
	ProductStatusInactive ProductStatus = "inactive"
	ProductStatusArchived ProductStatus = "archived"
)

// ProductType tells physical goods (shipping fields allowed) from services (everything else).
type ProductType string

// Product types.
const (
	ProductTypeService ProductType = "service"
	ProductTypeGood    ProductType = "good"
)

// Product field limits the SDK checks before sending.
const (
	MaxProductImages             = 8
	MaxProductMarketingFeatures  = 15
	MinStatementDescriptorLength = 5
	MaxStatementDescriptorLength = 22
	MaxProductUnitLabelLength    = 12
	MaxProductURLLength          = 2048
)

// PackageDimensions are the shipping dimensions of a good.
type PackageDimensions struct {
	Height float64 `json:"height"`
	Length float64 `json:"length"`
	Weight float64 `json:"weight"`
	Width  float64 `json:"width"`
}

// ProductMarketingFeature is one bullet point shown on checkout.
type ProductMarketingFeature struct {
	Name string `json:"name"`
}

// Product is a catalog item. It carries its prices and the expanded default price.
type Product struct {
	// Object is always "product".
	Object      string        `json:"object"`
	ID          string        `json:"id"`
	AccountID   string        `json:"account_id"`
	LookupKey   string        `json:"lookup_key"`
	Name        string        `json:"name"`
	Description *string       `json:"description"`
	Status      ProductStatus `json:"status"`
	// Active is true when Status is active.
	Active              bool                      `json:"active"`
	Type                ProductType               `json:"type"`
	Category            *string                   `json:"category"`
	Images              []string                  `json:"images"`
	MarketingFeatures   []ProductMarketingFeature `json:"marketing_features"`
	PackageDimensions   *PackageDimensions        `json:"package_dimensions"`
	Shippable           *bool                     `json:"shippable"`
	StatementDescriptor *string                   `json:"statement_descriptor"`
	TaxCode             *string                   `json:"tax_code"`
	UnitLabel           *string                   `json:"unit_label"`
	// EntitlementPriority decides config entitlement merges: the highest value wins.
	EntitlementPriority int64      `json:"entitlement_priority"`
	URL                 *string    `json:"url"`
	DefaultPriceID      *string    `json:"default_price_id"`
	DefaultPrice        *Price     `json:"default_price"`
	Metadata            Metadata   `json:"metadata"`
	Prices              []Price    `json:"prices"`
	ArchivedAt          *time.Time `json:"archived_at"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// ProductUsage counts what references a product.
type ProductUsage struct {
	// Object is always "product_usage".
	Object                   string `json:"object"`
	ProductID                string `json:"product_id"`
	Prices                   int64  `json:"prices"`
	Payments                 int64  `json:"payments"`
	Charges                  int64  `json:"charges"`
	CheckoutSessionLineItems int64  `json:"checkout_session_line_items"`
	PaymentLinkLineItems     int64  `json:"payment_link_line_items"`
	InvoiceLineItems         int64  `json:"invoice_line_items"`
	// Deletable is false once anything references the product; archive it instead.
	Deletable bool `json:"deletable"`
}

// DeleteProductResult is the reply of [ProductsService.Delete].
type DeleteProductResult struct {
	Success bool `json:"success"`
}

// productHTTPSURL is the API's image check: an absolute https URL without credentials, trimmed first.
func productHTTPSURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil
}

// productFieldsOK checks the catalog detail fields create and update share.
func productFieldsOK(v *validation, images []string, features []ProductMarketingFeature, descriptor, unitLabel *string, metadata Metadata) {
	if len(images) > MaxProductImages {
		v.add("images", fmt.Sprintf("must have at most %d items", MaxProductImages))
	}
	for i, image := range images {
		if utf8.RuneCountInString(strings.TrimSpace(image)) > MaxProductURLLength || !productHTTPSURL(image) {
			v.add(indexPath("images", i, ""), "must be an absolute https URL")
		}
	}
	if len(features) > MaxProductMarketingFeatures {
		v.add("marketing_features", fmt.Sprintf("must have at most %d items", MaxProductMarketingFeatures))
	}
	if descriptor != nil {
		length := utf8.RuneCountInString(strings.TrimSpace(*descriptor))
		if length < MinStatementDescriptorLength || length > MaxStatementDescriptorLength {
			v.add("statement_descriptor", fmt.Sprintf("must be %d to %d characters", MinStatementDescriptorLength, MaxStatementDescriptorLength))
		}
	}
	if unitLabel != nil && utf8.RuneCountInString(strings.TrimSpace(*unitLabel)) > MaxProductUnitLabelLength {
		v.add("unit_label", fmt.Sprintf("must be at most %d characters", MaxProductUnitLabelLength))
	}
	priceCatalogMetadata(v, "metadata", metadata)
}

// ProductCreateParams creates a product.
type ProductCreateParams struct {
	// AccountID is sent in the request body. Leave it empty with an API key: the key's account is used.
	AccountID *string `json:"account_id,omitempty"`
	Name      string  `json:"name"`
	// LookupKey is unique per account. Generated when omitted.
	LookupKey *string `json:"lookup_key,omitempty"`
	// Status is active or inactive.
	Status *ProductStatus `json:"status,omitempty"`
	// Type is immutable after creation.
	Type        *ProductType `json:"type,omitempty"`
	Description *string      `json:"description,omitempty"`
	Category    *string      `json:"category,omitempty"`
	// Images are up to 8 absolute https URLs.
	Images []string `json:"images,omitempty"`
	// MarketingFeatures are up to 15 bullet points shown on checkout.
	MarketingFeatures []ProductMarketingFeature `json:"marketing_features,omitempty"`
	// PackageDimensions is for goods only.
	PackageDimensions *PackageDimensions `json:"package_dimensions,omitempty"`
	// Shippable is for goods only.
	Shippable *bool `json:"shippable,omitempty"`
	// StatementDescriptor is 5 to 22 characters shown on card statements.
	StatementDescriptor *string `json:"statement_descriptor,omitempty"`
	TaxCode             *string `json:"tax_code,omitempty"`
	// UnitLabel is for example "seat" or "GB", up to 12 characters.
	UnitLabel *string `json:"unit_label,omitempty"`
	// EntitlementPriority decides config entitlement merges: the highest value wins.
	EntitlementPriority *int64 `json:"entitlement_priority,omitempty"`
	// URL is the public product page.
	URL *string `json:"url,omitempty"`
	// Metadata holds flat scalars only: up to 50 keys, keys up to 40 and string values up to 500 characters.
	Metadata Metadata `json:"metadata,omitempty"`
	// DefaultPriceData creates the first price and sets it as the default, atomically with the product.
	DefaultPriceData *PriceDraft `json:"default_price_data,omitempty"`
}

func (p *ProductCreateParams) validate(v *validation) {
	if p.AccountID != nil && *p.AccountID == "" {
		v.add("account_id", "must not be empty")
	}
	v.required("name", p.Name)
	if p.Status != nil {
		v.oneOf("status", string(*p.Status), string(ProductStatusActive), string(ProductStatusInactive))
	}
	if p.Type != nil {
		v.oneOf("type", string(*p.Type), string(ProductTypeService), string(ProductTypeGood))
	}
	productFieldsOK(v, p.Images, p.MarketingFeatures, p.StatementDescriptor, p.UnitLabel, p.Metadata)
	if p.DefaultPriceData != nil {
		p.DefaultPriceData.validateAt(v, "default_price_data.")
	}
}

// ProductUpdateParams changes catalog fields and the default price. Change the status with
// [ProductsService.UpdateStatus]; the type is immutable. Fields that are a [Nullable] are cleared with [Null]. An
// empty, non-nil Images or MarketingFeatures slice is sent and clears the list.
type ProductUpdateParams struct {
	LookupKey *string `json:"lookup_key,omitempty"`
	Name      *string `json:"name,omitempty"`
	// DefaultPriceID is an active price of this product; [Null] unsets it.
	DefaultPriceID      Nullable[string]            `json:"default_price_id,omitzero"`
	Description         Nullable[string]            `json:"description,omitzero"`
	Category            Nullable[string]            `json:"category,omitzero"`
	Images              []string                    `json:"images,omitzero"`
	MarketingFeatures   []ProductMarketingFeature   `json:"marketing_features,omitzero"`
	PackageDimensions   Nullable[PackageDimensions] `json:"package_dimensions,omitzero"`
	Shippable           Nullable[bool]              `json:"shippable,omitzero"`
	StatementDescriptor Nullable[string]            `json:"statement_descriptor,omitzero"`
	TaxCode             Nullable[string]            `json:"tax_code,omitzero"`
	UnitLabel           Nullable[string]            `json:"unit_label,omitzero"`
	EntitlementPriority *int64                      `json:"entitlement_priority,omitempty"`
	URL                 Nullable[string]            `json:"url,omitzero"`
	Metadata            Metadata                    `json:"metadata,omitempty"`
}

func productNullableValue[T any](n Nullable[T]) *T {
	if value, ok := n.Get(); ok {
		return &value
	}
	return nil
}

func (p *ProductUpdateParams) validate(v *validation) {
	productFieldsOK(v, p.Images, p.MarketingFeatures, productNullableValue(p.StatementDescriptor), productNullableValue(p.UnitLabel), p.Metadata)
}

// ProductListParams filters the product list.
type ProductListParams struct {
	PageParams
	AccountID *string        `query:"account_id"`
	Status    *ProductStatus `query:"status"`
	Type      *ProductType   `query:"type"`
	Category  *string        `query:"category"`
	// Query matches the id, name, lookup key or description.
	Query *string `query:"query"`
}

func (p *ProductListParams) validate(v *validation) {
	p.validatePage(v)
	if p.Status != nil {
		v.oneOf("status", string(*p.Status), string(ProductStatusActive), string(ProductStatusInactive), string(ProductStatusArchived))
	}
	if p.Type != nil {
		v.oneOf("type", string(*p.Type), string(ProductTypeService), string(ProductTypeGood))
	}
}

// productStatusBody is the body of a status change.
type productStatusBody struct {
	Status ProductStatus `json:"status"`
}

func (p *productStatusBody) validate(v *validation) {
	v.required("status", string(p.Status))
	v.oneOf("status", string(p.Status), string(ProductStatusActive), string(ProductStatusInactive), string(ProductStatusArchived))
}

// ProductsService manages the account's catalog.
type ProductsService struct {
	b *backend
	// Prices manages the prices of one product.
	Prices *ProductPricesService
	// Features manages the feature values attached to a product and its per-price overrides.
	Features *ProductFeaturesService
}

func newProductsService(b *backend) *ProductsService {
	return &ProductsService{b: b, Prices: &ProductPricesService{b: b}, Features: &ProductFeaturesService{b: b}}
}

// Create adds a product, optionally with its default price, atomically. It answers 201.
func (s *ProductsService) Create(ctx context.Context, params *ProductCreateParams, opts ...RequestOption) (*Product, error) {
	if params == nil {
		params = &ProductCreateParams{}
	}
	return call[Product](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "products"},
		body: params, params: params, label: "products.create params",
	}, opts)
}

// Get returns a product with its prices. The product id identifies the account.
func (s *ProductsService) Get(ctx context.Context, productID string, opts ...RequestOption) (*Product, error) {
	return call[Product](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "products", productID}}, opts)
}

// Usage counts what references a product and says whether it can still be deleted.
func (s *ProductsService) Usage(ctx context.Context, productID string, opts ...RequestOption) (*ProductUsage, error) {
	return call[ProductUsage](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "products", productID, "usage"}}, opts)
}

// List returns one page of products, newest first, with their prices.
func (s *ProductsService) List(ctx context.Context, params *ProductListParams, opts ...RequestOption) (*Page[Product], error) {
	return callPage[Product](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "products"},
		query: params, params: params, label: "products.list params",
	}, opts)
}

// ListAutoPaging iterates over every product from the page params selects, fetching pages as needed.
func (s *ProductsService) ListAutoPaging(ctx context.Context, params *ProductListParams, opts ...RequestOption) iter.Seq2[Product, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Product], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Update changes catalog fields and the default price of a product.
func (s *ProductsService) Update(ctx context.Context, productID string, params *ProductUpdateParams, opts ...RequestOption) (*Product, error) {
	if params == nil {
		params = &ProductUpdateParams{}
	}
	return call[Product](ctx, s.b, &request{
		method: http.MethodPut, segments: []string{"v1", "products", productID},
		body: params, params: params, label: "products.update params",
	}, opts)
}

// UpdateStatus moves a product between active, inactive and archived. Archiving is terminal.
func (s *ProductsService) UpdateStatus(ctx context.Context, productID string, status ProductStatus, opts ...RequestOption) (*Product, error) {
	body := &productStatusBody{Status: status}
	return call[Product](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "products", productID, "status"},
		body: body, params: body, label: "products.updateStatus status",
	}, opts)
}

// Delete deletes a product without prices that nothing references. Archive every other product.
func (s *ProductsService) Delete(ctx context.Context, productID string, opts ...RequestOption) (*DeleteProductResult, error) {
	return call[DeleteProductResult](ctx, s.b, &request{method: http.MethodDelete, segments: []string{"v1", "products", productID}}, opts)
}

// ProductFeature is a feature value attached to a product, or to one price of it.
type ProductFeature struct {
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	ProductID string `json:"product_id"`
	// PriceID is nil when the value applies to every price of the product. A price row wins for that price.
	PriceID   *string          `json:"price_id"`
	FeatureID string           `json:"feature_id"`
	Value     EntitlementValue `json:"value"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
}

// ProductFeatureListParams names the account of the product. Leave it empty with an API key.
type ProductFeatureListParams struct {
	AccountID *string `query:"account_id"`
}

// ProductFeatureSetParams attaches a feature value to a product or to one of its prices.
type ProductFeatureSetParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key.
	AccountID *string `json:"-" query:"account_id"`
	// PriceID sets an override for that price only. Nil: the product-level value.
	PriceID *string          `json:"price_id,omitempty"`
	Value   EntitlementValue `json:"value"`
}

func (p *ProductFeatureSetParams) validate(v *validation) {
	if p.PriceID != nil && *p.PriceID == "" {
		v.add("price_id", "must not be empty")
	}
	p.Value.validateAt(v, "value")
}

// ProductFeatureRemoveParams selects what [ProductFeaturesService.Remove] detaches.
type ProductFeatureRemoveParams struct {
	AccountID *string `query:"account_id"`
	// PriceID removes the override of this price instead of the product-level value.
	PriceID *string `query:"price_id"`
}

func (p *ProductFeatureRemoveParams) validate(v *validation) {
	if p.PriceID != nil && *p.PriceID == "" {
		v.add("price_id", "must not be empty")
	}
}

// ProductFeaturesService manages the feature values of one product. The product id identifies the account, so
// AccountID is only needed to name another account explicitly.
type ProductFeaturesService struct{ b *backend }

// List returns the product-level values and the per-price overrides of the product, in one list.
func (s *ProductFeaturesService) List(ctx context.Context, productID string, params *ProductFeatureListParams, opts ...RequestOption) ([]ProductFeature, error) {
	return callList[ProductFeature](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "products", productID, "features"}, query: params,
	}, opts)
}

// Set attaches the feature to the product, or updates its value. Set PriceID for an override of one price.
func (s *ProductFeaturesService) Set(ctx context.Context, productID, featureID string, params *ProductFeatureSetParams, opts ...RequestOption) (*ProductFeature, error) {
	if params == nil {
		params = &ProductFeatureSetParams{}
	}
	return call[ProductFeature](ctx, s.b, &request{
		method: http.MethodPut, segments: []string{"v1", "products", productID, "features", featureID},
		query: params, body: params, params: params, label: "products.features.set params",
	}, opts)
}

// Remove detaches the feature from the product, or from one price when PriceID is set.
func (s *ProductFeaturesService) Remove(ctx context.Context, productID, featureID string, params *ProductFeatureRemoveParams, opts ...RequestOption) error {
	return callVoid(ctx, s.b, &request{
		method: http.MethodDelete, segments: []string{"v1", "products", productID, "features", featureID},
		query: params, params: params, label: "products.features.remove params",
	}, opts)
}
