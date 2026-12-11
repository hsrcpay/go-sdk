package hsrcpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"regexp"
	"sort"
	"time"
)

// FeatureType is the kind of a feature. It is fixed at creation and decides which [EntitlementValue] shape product
// features and grants of the feature carry.
type FeatureType string

// Feature types.
const (
	FeatureTypeBoolean  FeatureType = "boolean"
	FeatureTypeConfig   FeatureType = "config"
	FeatureTypeCapacity FeatureType = "capacity"
	FeatureTypeMetered  FeatureType = "metered"
	FeatureTypeRate     FeatureType = "rate"
	FeatureTypeCredit   FeatureType = "credit"
)

// FeatureStatus tells active features from archived ones. Archived features produce no entitlements.
type FeatureStatus string

// Feature statuses.
const (
	FeatureStatusActive   FeatureStatus = "active"
	FeatureStatusArchived FeatureStatus = "archived"
)

// FeatureAggregation says how several sources of one feature merge into one effective value. The first value the
// feature type allows is the default.
type FeatureAggregation string

// Feature aggregations.
const (
	FeatureAggregationAny      FeatureAggregation = "any"
	FeatureAggregationPriority FeatureAggregation = "priority"
	FeatureAggregationUnion    FeatureAggregation = "union"
	FeatureAggregationMax      FeatureAggregation = "max"
	FeatureAggregationMin      FeatureAggregation = "min"
	FeatureAggregationSum      FeatureAggregation = "sum"
)

// FeatureConfigKind is the value shape of a config feature.
type FeatureConfigKind string

// Feature config kinds.
const (
	FeatureConfigKindString     FeatureConfigKind = "string"
	FeatureConfigKindNumber     FeatureConfigKind = "number"
	FeatureConfigKindBoolean    FeatureConfigKind = "boolean"
	FeatureConfigKindStringList FeatureConfigKind = "string_list"
)

// EntitlementPeriod is the reset period of a metered allowance or of a per-period credit grant.
type EntitlementPeriod string

// Entitlement periods.
const (
	EntitlementPeriodDay   EntitlementPeriod = "day"
	EntitlementPeriodWeek  EntitlementPeriod = "week"
	EntitlementPeriodMonth EntitlementPeriod = "month"
)

// MeteredOnExceed says what happens when metered usage passes its limit.
type MeteredOnExceed string

// Metered exceed behaviors.
const (
	MeteredOnExceedBlock  MeteredOnExceed = "block"
	MeteredOnExceedBill   MeteredOnExceed = "bill"
	MeteredOnExceedNotify MeteredOnExceed = "notify"
)

// RateWindow is the window of a rate limit.
type RateWindow string

// Rate windows.
const (
	RateWindowSecond RateWindow = "second"
	RateWindowMinute RateWindow = "minute"
	RateWindowHour   RateWindow = "hour"
	RateWindowDay    RateWindow = "day"
)

// CreditGrant says whether a credit entitlement is granted once or at every period start.
type CreditGrant string

// Credit grant cadences.
const (
	CreditGrantOnce      CreditGrant = "once"
	CreditGrantPerPeriod CreditGrant = "per_period"
)

// featureDecimalPattern is a non-negative decimal with at most 9 fractional digits: credit amounts, metered limits
// and thresholds.
var featureDecimalPattern = regexp.MustCompile(`^\d+(\.\d{1,9})?$`)

// featureLookupKeyPattern is the API's lookup key rule: lowercase letters, digits, '_', '.' or '-', starting with a
// letter or digit.
var featureLookupKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*$`)

const featureLookupKeyMaxLength = 128

// EntitlementLimit is the limit of a capacity, metered or rate entitlement. Capacity and rate limits are whole
// numbers (sent as JSON numbers), metered limits are decimal strings, and capacity and metered limits may be
// "unlimited". Build one with [UnlimitedLimit], [CountLimit] or [DecimalLimit]; set exactly one form.
type EntitlementLimit struct {
	// Unlimited is set for the "unlimited" limit.
	Unlimited bool
	// Count is the whole-number limit of capacity and rate values.
	Count *int64
	// Decimal is the decimal-string limit of metered values, for example "1000" or "2.5".
	Decimal string
}

// UnlimitedLimit returns the "unlimited" limit, allowed for capacity and metered values.
func UnlimitedLimit() *EntitlementLimit { return &EntitlementLimit{Unlimited: true} }

// CountLimit returns a whole-number limit for capacity and rate values.
func CountLimit(n int64) *EntitlementLimit { return &EntitlementLimit{Count: &n} }

// DecimalLimit returns a decimal-string limit for metered values. "unlimited" is turned into [UnlimitedLimit].
func DecimalLimit(decimal string) *EntitlementLimit {
	if decimal == "unlimited" {
		return UnlimitedLimit()
	}
	return &EntitlementLimit{Decimal: decimal}
}

// String returns the limit as text: "unlimited", the count or the decimal.
func (l EntitlementLimit) String() string {
	switch {
	case l.Unlimited:
		return "unlimited"
	case l.Count != nil:
		return fmt.Sprint(*l.Count)
	default:
		return l.Decimal
	}
}

// MarshalJSON writes "unlimited", the count as a number or the decimal as a string.
func (l EntitlementLimit) MarshalJSON() ([]byte, error) {
	switch {
	case l.Unlimited:
		return []byte(`"unlimited"`), nil
	case l.Count != nil:
		return json.Marshal(*l.Count)
	default:
		return json.Marshal(l.Decimal)
	}
}

// UnmarshalJSON reads a number into Count, "unlimited" into Unlimited and any other string into Decimal.
func (l *EntitlementLimit) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	*l = EntitlementLimit{}
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		if text == "unlimited" {
			l.Unlimited = true
		} else {
			l.Decimal = text
		}
		return nil
	}
	var n int64
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	l.Count = &n
	return nil
}

// CreditRollover says whether unused credit carries into the next period, capped at Max when given.
type CreditRollover struct {
	Enabled bool `json:"enabled"`
	// Max is a decimal string.
	Max *string `json:"max,omitempty"`
}

// EntitlementValue is the typed value of a product feature or an entitlement grant, and the effective value the API
// resolves. Type must match the feature type; the API checks that. Only the fields of the chosen type may be set.
// Build one with [BooleanEntitlement], [ConfigEntitlement], [CapacityEntitlement], [UnlimitedCapacityEntitlement],
// [MeteredEntitlement], [RateEntitlement] or [CreditEntitlement] and set optional fields afterwards.
//
// Credit amounts, metered limits and thresholds are decimal strings, never JSON numbers.
type EntitlementValue struct {
	Type FeatureType `json:"type"`
	// Value is the config value (config): a string, a number, a bool or a []string.
	Value any `json:"value,omitempty"`
	// Limit is a whole number or "unlimited" (capacity), a decimal string or "unlimited" (metered), a positive whole
	// number (rate).
	Limit *EntitlementLimit `json:"limit,omitempty"`
	// PerUnit multiplies the value by the subscription quantity (capacity, metered, credit).
	PerUnit *bool `json:"per_unit,omitempty"`
	// Period is the reset period (metered, required) or the grant period (credit).
	Period *EntitlementPeriod `json:"period,omitempty"`
	// OnExceed is what happens past the limit (metered, required).
	OnExceed *MeteredOnExceed `json:"on_exceed,omitempty"`
	// OveragePriceID is the price that bills usage past the limit (metered).
	OveragePriceID *string `json:"overage_price_id,omitempty"`
	// WarnAt lists decimal thresholds that raise a near_limit warning (metered).
	WarnAt []string `json:"warn_at,omitempty"`
	// Window is the rate window (rate, required).
	Window *RateWindow `json:"window,omitempty"`
	// Burst is the extra allowance above the rate (rate).
	Burst *int64 `json:"burst,omitempty"`
	// Amount is the decimal credit amount (credit, required).
	Amount *string `json:"amount,omitempty"`
	// Grant is once or per_period (credit, required).
	Grant *CreditGrant `json:"grant,omitempty"`
	// Rollover carries unused credit into the next period (credit).
	Rollover *CreditRollover `json:"rollover,omitempty"`
	// ExpiresAfterDays makes granted credit expire (credit).
	ExpiresAfterDays *int64 `json:"expires_after_days,omitempty"`
}

// BooleanEntitlement returns the value of a boolean feature.
func BooleanEntitlement() EntitlementValue { return EntitlementValue{Type: FeatureTypeBoolean} }

// ConfigEntitlement returns the value of a config feature. value is a string, a number, a bool or a []string.
func ConfigEntitlement(value any) EntitlementValue {
	return EntitlementValue{Type: FeatureTypeConfig, Value: value}
}

// CapacityEntitlement returns the value of a capacity feature with a whole-number limit.
func CapacityEntitlement(limit int64) EntitlementValue {
	return EntitlementValue{Type: FeatureTypeCapacity, Limit: CountLimit(limit)}
}

// UnlimitedCapacityEntitlement returns the value of a capacity feature without a limit.
func UnlimitedCapacityEntitlement() EntitlementValue {
	return EntitlementValue{Type: FeatureTypeCapacity, Limit: UnlimitedLimit()}
}

// MeteredEntitlement returns the value of a metered feature. limit is a decimal string or "unlimited".
func MeteredEntitlement(limit string, period EntitlementPeriod, onExceed MeteredOnExceed) EntitlementValue {
	return EntitlementValue{Type: FeatureTypeMetered, Limit: DecimalLimit(limit), Period: &period, OnExceed: &onExceed}
}

// RateEntitlement returns the value of a rate feature: limit calls per window.
func RateEntitlement(limit int64, window RateWindow) EntitlementValue {
	return EntitlementValue{Type: FeatureTypeRate, Limit: CountLimit(limit), Window: &window}
}

// CreditEntitlement returns the value of a credit feature. amount is a decimal string.
func CreditEntitlement(amount string, grant CreditGrant) EntitlementValue {
	return EntitlementValue{Type: FeatureTypeCredit, Amount: &amount, Grant: &grant}
}

// featureValueFields lists the fields each value type accepts besides type. The API rejects any other field.
var featureValueFields = map[FeatureType][]string{
	FeatureTypeBoolean:  {},
	FeatureTypeConfig:   {"value"},
	FeatureTypeCapacity: {"limit", "per_unit"},
	FeatureTypeMetered:  {"limit", "period", "on_exceed", "overage_price_id", "warn_at", "per_unit"},
	FeatureTypeRate:     {"limit", "window", "burst"},
	FeatureTypeCredit:   {"amount", "grant", "period", "rollover", "expires_after_days", "per_unit"},
}

func (e *EntitlementValue) setFields() []string {
	set := map[string]bool{
		"value": e.Value != nil, "limit": e.Limit != nil, "per_unit": e.PerUnit != nil, "period": e.Period != nil,
		"on_exceed": e.OnExceed != nil, "overage_price_id": e.OveragePriceID != nil, "warn_at": e.WarnAt != nil,
		"window": e.Window != nil, "burst": e.Burst != nil, "amount": e.Amount != nil, "grant": e.Grant != nil,
		"rollover": e.Rollover != nil, "expires_after_days": e.ExpiresAfterDays != nil,
	}
	names := make([]string, 0, len(set))
	for name, isSet := range set {
		if isSet {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func featurePeriodOK(v *validation, path string, period *EntitlementPeriod) {
	if period != nil {
		v.oneOf(path, string(*period), string(EntitlementPeriodDay), string(EntitlementPeriodWeek), string(EntitlementPeriodMonth))
	}
}

func featureDecimal(v *validation, path, value string) {
	if !featureDecimalPattern.MatchString(value) {
		v.add(path, "must be a non-negative decimal with at most 9 fractional digits")
	}
}

// validateAt checks the value against the API's value schema, with issue paths under path.
func (e *EntitlementValue) validateAt(v *validation, path string) {
	at := func(field string) string { return path + "." + field }
	allowed, known := featureValueFields[e.Type]
	if !known {
		if e.Type == "" {
			v.add(at("type"), "is required")
		} else {
			v.add(at("type"), "must be one of boolean, config, capacity, metered, rate, credit")
		}
		return
	}
	permitted := map[string]bool{}
	for _, name := range allowed {
		permitted[name] = true
	}
	for _, name := range e.setFields() {
		if !permitted[name] {
			v.add(at(name), "is not allowed for type "+string(e.Type))
		}
	}
	switch e.Type {
	case FeatureTypeConfig:
		if e.Value == nil {
			v.add(at("value"), "is required")
		} else if !featureConfigValueOK(e.Value) {
			v.add(at("value"), "must be a string, a number, a bool or a list of strings")
		}
	case FeatureTypeCapacity:
		switch {
		case e.Limit == nil:
			v.add(at("limit"), "is required")
		case e.Limit.Unlimited:
		case e.Limit.Count == nil:
			v.add(at("limit"), "must be a whole number or unlimited")
		case *e.Limit.Count < 0:
			v.add(at("limit"), "must not be negative")
		}
	case FeatureTypeMetered:
		switch {
		case e.Limit == nil:
			v.add(at("limit"), "is required")
		case e.Limit.Unlimited:
		case e.Limit.Count != nil:
			v.add(at("limit"), "must be a decimal string or unlimited")
		default:
			featureDecimal(v, at("limit"), e.Limit.Decimal)
		}
		if e.Period == nil {
			v.add(at("period"), "is required")
		}
		featurePeriodOK(v, at("period"), e.Period)
		if e.OnExceed == nil {
			v.add(at("on_exceed"), "is required")
		} else {
			v.oneOf(at("on_exceed"), string(*e.OnExceed), string(MeteredOnExceedBlock), string(MeteredOnExceedBill), string(MeteredOnExceedNotify))
		}
		if e.OveragePriceID != nil && *e.OveragePriceID == "" {
			v.add(at("overage_price_id"), "must not be empty")
		}
		for i, threshold := range e.WarnAt {
			featureDecimal(v, indexPath(at("warn_at"), i, ""), threshold)
		}
	case FeatureTypeRate:
		switch {
		case e.Limit == nil:
			v.add(at("limit"), "is required")
		case e.Limit.Count == nil:
			v.add(at("limit"), "must be a whole number")
		case *e.Limit.Count <= 0:
			v.add(at("limit"), "must be positive")
		}
		if e.Window == nil {
			v.add(at("window"), "is required")
		} else {
			v.oneOf(at("window"), string(*e.Window), string(RateWindowSecond), string(RateWindowMinute), string(RateWindowHour), string(RateWindowDay))
		}
		v.nonNegative(at("burst"), e.Burst)
	case FeatureTypeCredit:
		if e.Amount == nil {
			v.add(at("amount"), "is required")
		} else {
			featureDecimal(v, at("amount"), *e.Amount)
		}
		if e.Grant == nil {
			v.add(at("grant"), "is required")
		} else {
			v.oneOf(at("grant"), string(*e.Grant), string(CreditGrantOnce), string(CreditGrantPerPeriod))
		}
		featurePeriodOK(v, at("period"), e.Period)
		if e.Rollover != nil && e.Rollover.Max != nil {
			featureDecimal(v, at("rollover.max"), *e.Rollover.Max)
		}
		v.positive(at("expires_after_days"), e.ExpiresAfterDays)
	}
}

func featureConfigValueOK(value any) bool {
	switch typed := value.(type) {
	case []string:
		return true
	case []any:
		for _, item := range typed {
			if _, ok := item.(string); !ok {
				return false
			}
		}
		return true
	default:
		return featureScalarOK(value)
	}
}

func featureScalarOK(value any) bool {
	switch value.(type) {
	case string, bool, json.Number,
		int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return true
	default:
		return false
	}
}

// Feature is a unit that entitlements, product features and grants refer to.
type Feature struct {
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	// LookupKey is the stable key entitlement checks use.
	LookupKey   string             `json:"lookup_key"`
	Name        string             `json:"name"`
	Description *string            `json:"description"`
	Type        FeatureType        `json:"type"`
	Aggregation FeatureAggregation `json:"aggregation"`
	// ConfigKind is set for config features only.
	ConfigKind *FeatureConfigKind `json:"config_kind"`
	// AllowedValues restricts the values of a config feature: strings, numbers or bools.
	AllowedValues []any         `json:"allowed_values"`
	UnitLabel     *string       `json:"unit_label"`
	MeterID       *string       `json:"meter_id"`
	Status        FeatureStatus `json:"status"`
	Metadata      Metadata      `json:"metadata"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

// FeatureScopeParams names the account of a call that addresses one feature by id. Leave it empty with an API key.
type FeatureScopeParams struct {
	AccountID *string `query:"account_id"`
}

// FeatureCreateParams creates a feature.
type FeatureCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID *string `json:"-" query:"account_id"`
	// LookupKey uses lowercase letters, digits, '_', '.' or '-', starts with a letter or digit, up to 128 characters.
	LookupKey   string  `json:"lookup_key"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	// Type is fixed after creation.
	Type FeatureType `json:"type"`
	// Aggregation defaults to the first aggregation allowed for Type.
	Aggregation *FeatureAggregation `json:"aggregation,omitempty"`
	// ConfigKind is required for config features.
	ConfigKind *FeatureConfigKind `json:"config_kind,omitempty"`
	// AllowedValues lists the allowed config values: strings, numbers or bools.
	AllowedValues []any `json:"allowed_values,omitempty"`
	// UnitLabel is required for capacity and credit features.
	UnitLabel *string `json:"unit_label,omitempty"`
	// MeterID is required for metered and credit features and must name an active meter of the account. Fixed after
	// creation.
	MeterID  *string  `json:"meter_id,omitempty"`
	Metadata Metadata `json:"metadata,omitempty"`
}

func featureTypeOK(v *validation, path string, value FeatureType) {
	v.oneOf(path, string(value), string(FeatureTypeBoolean), string(FeatureTypeConfig), string(FeatureTypeCapacity),
		string(FeatureTypeMetered), string(FeatureTypeRate), string(FeatureTypeCredit))
}

func featureAggregationOK(v *validation, path string, value *FeatureAggregation) {
	if value != nil {
		v.oneOf(path, string(*value), string(FeatureAggregationAny), string(FeatureAggregationPriority),
			string(FeatureAggregationUnion), string(FeatureAggregationMax), string(FeatureAggregationMin), string(FeatureAggregationSum))
	}
}

func (p *FeatureCreateParams) validate(v *validation) {
	switch {
	case p.LookupKey == "":
		v.add("lookup_key", "is required")
	case len(p.LookupKey) > featureLookupKeyMaxLength:
		v.add("lookup_key", fmt.Sprintf("must be at most %d characters", featureLookupKeyMaxLength))
	case !featureLookupKeyPattern.MatchString(p.LookupKey):
		v.add("lookup_key", "uses lowercase letters, digits, '_', '.' or '-'")
	}
	if p.Name == "" {
		v.add("name", "is required")
	}
	v.required("type", string(p.Type))
	featureTypeOK(v, "type", p.Type)
	featureAggregationOK(v, "aggregation", p.Aggregation)
	if p.ConfigKind != nil {
		v.oneOf("config_kind", string(*p.ConfigKind), string(FeatureConfigKindString), string(FeatureConfigKindNumber),
			string(FeatureConfigKindBoolean), string(FeatureConfigKindStringList))
	}
	for i, value := range p.AllowedValues {
		if !featureScalarOK(value) {
			v.add(indexPath("allowed_values", i, ""), "must be a string, a number or a bool")
		}
	}
	if p.UnitLabel != nil && *p.UnitLabel == "" {
		v.add("unit_label", "must not be empty")
	}
	if p.MeterID != nil && *p.MeterID == "" {
		v.add("meter_id", "must not be empty")
	}
}

// FeatureListParams filters the feature list.
type FeatureListParams struct {
	PageParams
	AccountID *string      `query:"account_id"`
	LookupKey *string      `query:"lookup_key"`
	Type      *FeatureType `query:"type"`
	// Status lists archived features only when set to [FeatureStatusArchived].
	Status *FeatureStatus `query:"status"`
}

func (p *FeatureListParams) validate(v *validation) {
	p.validatePage(v)
	if p.LookupKey != nil && *p.LookupKey == "" {
		v.add("lookup_key", "must not be empty")
	}
	if p.Type != nil {
		featureTypeOK(v, "type", *p.Type)
	}
	if p.Status != nil {
		v.oneOf("status", string(*p.Status), string(FeatureStatusActive), string(FeatureStatusArchived))
	}
}

// FeatureUpdateParams changes a feature. Type and MeterID are fixed after creation: they are accepted only with the
// stored value, and a different value fails with 400 and ErrorCode "immutable_field".
type FeatureUpdateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key.
	AccountID *string `json:"-" query:"account_id"`
	Name      *string `json:"name,omitempty"`
	// Description is cleared with [Null].
	Description Nullable[string]    `json:"description,omitzero"`
	Aggregation *FeatureAggregation `json:"aggregation,omitempty"`
	Metadata    Metadata            `json:"metadata,omitempty"`
	Type        *FeatureType        `json:"type,omitempty"`
	MeterID     Nullable[string]    `json:"meter_id,omitzero"`
}

func (p *FeatureUpdateParams) validate(v *validation) {
	if p.Name != nil && *p.Name == "" {
		v.add("name", "must not be empty")
	}
	featureAggregationOK(v, "aggregation", p.Aggregation)
	if p.Type != nil {
		featureTypeOK(v, "type", *p.Type)
	}
	if meterID, ok := p.MeterID.Get(); ok && meterID == "" {
		v.add("meter_id", "must not be empty")
	}
}

// FeaturesService manages the account's features. Archived features produce no entitlements; features are never
// deleted.
type FeaturesService struct{ b *backend }

func newFeaturesService(b *backend) *FeaturesService { return &FeaturesService{b: b} }

// Create creates a feature. It answers 201.
func (s *FeaturesService) Create(ctx context.Context, params *FeatureCreateParams, opts ...RequestOption) (*Feature, error) {
	if params == nil {
		params = &FeatureCreateParams{}
	}
	return call[Feature](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "features"},
		query: params, body: params, params: params, label: "features.create params",
	}, opts)
}

// Get returns a feature.
func (s *FeaturesService) Get(ctx context.Context, featureID string, params *FeatureScopeParams, opts ...RequestOption) (*Feature, error) {
	return call[Feature](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "features", featureID}, query: params,
	}, opts)
}

// List returns one page of features. Archived features are listed only with Status archived.
func (s *FeaturesService) List(ctx context.Context, params *FeatureListParams, opts ...RequestOption) (*Page[Feature], error) {
	return callPage[Feature](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "features"},
		query: params, params: params, label: "features.list params",
	}, opts)
}

// ListAutoPaging iterates over every feature from the page params selects, fetching pages as needed.
func (s *FeaturesService) ListAutoPaging(ctx context.Context, params *FeatureListParams, opts ...RequestOption) iter.Seq2[Feature, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[Feature], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Update changes the name, description, aggregation or metadata of a feature. Changing Type or MeterID fails with
// 400 and ErrorCode "immutable_field" (the error's Details carry the field).
func (s *FeaturesService) Update(ctx context.Context, featureID string, params *FeatureUpdateParams, opts ...RequestOption) (*Feature, error) {
	if params == nil {
		params = &FeatureUpdateParams{}
	}
	return call[Feature](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "features", featureID},
		query: params, body: params, params: params, label: "features.update params",
	}, opts)
}

// Archive retires a feature. Archiving an archived feature succeeds.
func (s *FeaturesService) Archive(ctx context.Context, featureID string, params *FeatureScopeParams, opts ...RequestOption) (*Feature, error) {
	return call[Feature](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "features", featureID, "archive"}, query: params,
	}, opts)
}
