package hsrcpay

import (
	"context"
	"iter"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// AccountCountry is the country of an account.
type AccountCountry string

// Account countries.
const (
	AccountCountryUS AccountCountry = "US"
	AccountCountryTR AccountCountry = "TR"
)

// AccountTimezone is an IANA timezone the API accepts for an account.
type AccountTimezone string

// Account timezones.
const (
	AccountTimezoneEuropeIstanbul     AccountTimezone = "Europe/Istanbul"
	AccountTimezoneEuropeLondon       AccountTimezone = "Europe/London"
	AccountTimezoneEuropeBerlin       AccountTimezone = "Europe/Berlin"
	AccountTimezoneEuropeParis        AccountTimezone = "Europe/Paris"
	AccountTimezoneEuropeMoscow       AccountTimezone = "Europe/Moscow"
	AccountTimezoneAmericaNewYork     AccountTimezone = "America/New_York"
	AccountTimezoneAmericaChicago     AccountTimezone = "America/Chicago"
	AccountTimezoneAmericaDenver      AccountTimezone = "America/Denver"
	AccountTimezoneAmericaLosAngeles  AccountTimezone = "America/Los_Angeles"
	AccountTimezoneAmericaSaoPaulo    AccountTimezone = "America/Sao_Paulo"
	AccountTimezoneAsiaTokyo          AccountTimezone = "Asia/Tokyo"
	AccountTimezoneAsiaShanghai       AccountTimezone = "Asia/Shanghai"
	AccountTimezoneAsiaSingapore      AccountTimezone = "Asia/Singapore"
	AccountTimezoneAsiaDubai          AccountTimezone = "Asia/Dubai"
	AccountTimezoneAsiaKolkata        AccountTimezone = "Asia/Kolkata"
	AccountTimezoneAsiaBangkok        AccountTimezone = "Asia/Bangkok"
	AccountTimezoneAustraliaSydney    AccountTimezone = "Australia/Sydney"
	AccountTimezoneAustraliaMelbourne AccountTimezone = "Australia/Melbourne"
	AccountTimezoneAfricaJohannesburg AccountTimezone = "Africa/Johannesburg"
	AccountTimezoneAfricaCairo        AccountTimezone = "Africa/Cairo"
	AccountTimezonePacificAuckland    AccountTimezone = "Pacific/Auckland"
	AccountTimezonePacificHonolulu    AccountTimezone = "Pacific/Honolulu"
	AccountTimezoneUTC                AccountTimezone = "UTC"
)

var accountTimezones = []string{
	string(AccountTimezoneEuropeIstanbul), string(AccountTimezoneEuropeLondon), string(AccountTimezoneEuropeBerlin),
	string(AccountTimezoneEuropeParis), string(AccountTimezoneEuropeMoscow), string(AccountTimezoneAmericaNewYork),
	string(AccountTimezoneAmericaChicago), string(AccountTimezoneAmericaDenver), string(AccountTimezoneAmericaLosAngeles),
	string(AccountTimezoneAmericaSaoPaulo), string(AccountTimezoneAsiaTokyo), string(AccountTimezoneAsiaShanghai),
	string(AccountTimezoneAsiaSingapore), string(AccountTimezoneAsiaDubai), string(AccountTimezoneAsiaKolkata),
	string(AccountTimezoneAsiaBangkok), string(AccountTimezoneAustraliaSydney), string(AccountTimezoneAustraliaMelbourne),
	string(AccountTimezoneAfricaJohannesburg), string(AccountTimezoneAfricaCairo), string(AccountTimezonePacificAuckland),
	string(AccountTimezonePacificHonolulu), string(AccountTimezoneUTC),
}

// Account is a merchant account.
type Account struct {
	// Object is always "account".
	Object      string         `json:"object"`
	ID          string         `json:"id"`
	WorkspaceID *string        `json:"workspace_id"`
	Name        string         `json:"name"`
	Country     AccountCountry `json:"country"`
	Currency    Currency       `json:"currency"`
	Timezone    string         `json:"timezone"`
	// ProdAccountID is the live account of a sandbox account; nil on a live account.
	ProdAccountID *string   `json:"prod_account_id"`
	Deleted       bool      `json:"deleted"`
	Metadata      Metadata  `json:"metadata"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// AccountUpdateParams changes an account. Fields left out keep their value.
type AccountUpdateParams struct {
	Name     *string          `json:"name,omitempty"`
	Country  *AccountCountry  `json:"country,omitempty"`
	Currency *Currency        `json:"currency,omitempty"`
	Timezone *AccountTimezone `json:"timezone,omitempty"`
	// Metadata is merged into the stored metadata: keys you send overwrite, other keys stay.
	Metadata Metadata `json:"metadata,omitempty"`
}

func (p *AccountUpdateParams) validate(v *validation) {
	if p.Country != nil {
		v.required("country", string(*p.Country))
		v.oneOf("country", string(*p.Country), string(AccountCountryUS), string(AccountCountryTR))
	}
	if p.Currency != nil {
		v.required("currency", string(*p.Currency))
		v.oneOf("currency", string(*p.Currency), string(CurrencyUSD), string(CurrencyTRY), string(CurrencyEUR), string(CurrencyGBP))
	}
	if p.Timezone != nil {
		v.required("timezone", string(*p.Timezone))
		v.oneOf("timezone", string(*p.Timezone), accountTimezones...)
	}
	v.metadata("metadata", p.Metadata)
}

// AccountSettingSchema holds the constraints of a setting value.
type AccountSettingSchema struct {
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Step    *float64 `json:"step"`
	Unit    *string  `json:"unit"`
	Options []string `json:"options"`
}

// AccountSettingItem is one setting with its effective value, default and constraints.
type AccountSettingItem struct {
	Key         string `json:"key"`
	Group       string `json:"group"`
	Type        string `json:"type"`
	Label       string `json:"label"`
	Description string `json:"description"`
	// Value is the effective value, decoded as JSON.
	Value any `json:"value"`
	// Default is the default value, decoded as JSON.
	Default      any                  `json:"default"`
	IsOverridden bool                 `json:"is_overridden"`
	Schema       AccountSettingSchema `json:"schema"`
	Ceiling      *float64             `json:"ceiling"`
	// Sensitive settings cannot be changed with a secret key. See [SensitiveSettingKeys].
	Sensitive bool       `json:"sensitive"`
	UpdatedAt *time.Time `json:"updated_at"`
	UpdatedBy *string    `json:"updated_by"`
	// Hints is nil when the setting has none.
	Hints map[string]any `json:"hints"`
}

// AccountSettingsMode is the mode a settings set belongs to.
type AccountSettingsMode string

// Account settings modes.
const (
	AccountSettingsModeLive    AccountSettingsMode = "live"
	AccountSettingsModeSandbox AccountSettingsMode = "sandbox"
)

// AccountSettings is every setting of an account for the active mode (live or sandbox).
type AccountSettings struct {
	// Object is always "account_settings".
	Object   string               `json:"object"`
	Mode     AccountSettingsMode  `json:"mode"`
	Settings []AccountSettingItem `json:"settings"`
}

// SensitiveSettingKeys are the settings flagged sensitive in the platform registry. A secret key never holds the
// permission to change them, so the API refuses such changes with a secret key; the SDK refuses them before sending.
var SensitiveSettingKeys = []string{
	"routing.decline_class_overrides",
	"routing.three_ds_verified_non_secure_fallback",
	"payments.auto_reverse_duplicate_success",
	"card_data.cache_ttl",
}

// AccountSettingsUpdateParams changes settings, all or nothing.
type AccountSettingsUpdateParams struct {
	// Changes maps a setting key to its new value. A nil value is sent as null and resets the key to its default.
	Changes map[string]any `json:"changes"`
	// Expected maps a setting key to the UpdatedAt last read (nil when not overridden). A mismatch fails with 409
	// and ErrorCode "setting_conflict".
	Expected map[string]*string `json:"expected,omitempty"`
}

func (p *AccountSettingsUpdateParams) validate(v *validation) {
	if p.Changes == nil {
		v.add("changes", "is required")
	}
	for _, key := range SensitiveSettingKeys {
		if _, ok := p.Changes[key]; ok {
			v.add("changes."+key, key+" is sensitive and cannot be changed with a secret key")
		}
	}
}

// SettingsAuditAction is what a settings audit entry records.
type SettingsAuditAction string

// Settings audit actions.
const (
	SettingsAuditActionUpdated SettingsAuditAction = "settings.updated"
	SettingsAuditActionReset   SettingsAuditAction = "settings.reset"
)

// SettingsAuditActorType is who made a settings change.
type SettingsAuditActorType string

// Settings audit actor types.
const (
	SettingsAuditActorTypeUser   SettingsAuditActorType = "user"
	SettingsAuditActorTypeAPIKey SettingsAuditActorType = "api_key"
	SettingsAuditActorTypeSystem SettingsAuditActorType = "system"
)

// SettingsAuditEntry is one change of a setting.
type SettingsAuditEntry struct {
	// Object is always "account_audit_log".
	Object    string                 `json:"object"`
	ID        string                 `json:"id"`
	AccountID string                 `json:"account_id"`
	ActorType SettingsAuditActorType `json:"actor_type"`
	ActorID   string                 `json:"actor_id"`
	Action    SettingsAuditAction    `json:"action"`
	// ResourceType is always "account_setting".
	ResourceType string `json:"resource_type"`
	// ResourceID is the setting key.
	ResourceID string `json:"resource_id"`
	ScopeType  string `json:"scope_type"`
	ScopeID    string `json:"scope_id"`
	// Before is the old value, decoded as JSON.
	Before any `json:"before"`
	// After is the new value, decoded as JSON.
	After     any       `json:"after"`
	RequestID *string   `json:"request_id"`
	CreatedAt time.Time `json:"created_at"`
}

// AccountSettingsAuditParams filters the settings audit log.
type AccountSettingsAuditParams struct {
	// Key returns only entries for this setting key.
	Key *string `query:"key"`
	// Limit is 1 to 100. The API default is 50.
	Limit *int `query:"limit"`
	// StartingAfter is a cursor: the id of the last entry of the previous page.
	StartingAfter *string `query:"starting_after"`
}

func (p *AccountSettingsAuditParams) validate(v *validation) {
	if p.Key != nil && *p.Key == "" {
		v.add("key", "must not be empty")
	}
	accountLimit(v, p.Limit)
	if p.StartingAfter != nil && *p.StartingAfter == "" {
		v.add("starting_after", "must not be empty")
	}
}

// ActivityCategory groups activity events.
type ActivityCategory string

// Activity categories.
const (
	ActivityCategoryAccess   ActivityCategory = "ACCESS"
	ActivityCategoryChange   ActivityCategory = "CHANGE"
	ActivityCategorySecurity ActivityCategory = "SECURITY"
	ActivityCategoryBilling  ActivityCategory = "BILLING"
	ActivityCategorySystem   ActivityCategory = "SYSTEM"
	ActivityCategoryAdmin    ActivityCategory = "ADMIN"
)

// ActivityOutcome is how an audited action ended.
type ActivityOutcome string

// Activity outcomes.
const (
	ActivityOutcomeSuccess ActivityOutcome = "SUCCESS"
	ActivityOutcomeFailure ActivityOutcome = "FAILURE"
	ActivityOutcomeDenied  ActivityOutcome = "DENIED"
)

// ActivitySeverity is how important an activity event is.
type ActivitySeverity string

// Activity severities.
const (
	ActivitySeverityInfo     ActivitySeverity = "INFO"
	ActivitySeverityNotice   ActivitySeverity = "NOTICE"
	ActivitySeverityWarning  ActivitySeverity = "WARNING"
	ActivitySeverityCritical ActivitySeverity = "CRITICAL"
)

// ActivityActorType is who performed an audited action.
type ActivityActorType string

// Activity actor types.
const (
	ActivityActorTypeUser           ActivityActorType = "USER"
	ActivityActorTypeAPIKey         ActivityActorType = "API_KEY"
	ActivityActorTypePublishableKey ActivityActorType = "PUBLISHABLE_KEY"
	ActivityActorTypePartner        ActivityActorType = "PARTNER"
	ActivityActorTypeOperator       ActivityActorType = "OPERATOR"
	ActivityActorTypeSystem         ActivityActorType = "SYSTEM"
	ActivityActorTypeCustomer       ActivityActorType = "CUSTOMER"
	ActivityActorTypePublic         ActivityActorType = "PUBLIC"
)

var activityActorTypes = []string{
	string(ActivityActorTypeUser), string(ActivityActorTypeAPIKey), string(ActivityActorTypePublishableKey),
	string(ActivityActorTypePartner), string(ActivityActorTypeOperator), string(ActivityActorTypeSystem),
	string(ActivityActorTypeCustomer), string(ActivityActorTypePublic),
}

// AccountActivityActor is who performed an activity event. ID is set only for the account's own API keys; other
// actor ids stay hidden. Operator actions show as the platform.
type AccountActivityActor struct {
	Type  ActivityActorType `json:"type"`
	ID    *string           `json:"id"`
	Label *string           `json:"label"`
}

// AccountActivityResource is the resource an activity event is about.
type AccountActivityResource struct {
	Type  string  `json:"type"`
	ID    *string `json:"id"`
	Label *string `json:"label"`
}

// AccountActivityTarget is the secondary resource of an activity event.
type AccountActivityTarget struct {
	Type string  `json:"type"`
	ID   *string `json:"id"`
}

// AccountActivityChange is one changed field of an activity event.
type AccountActivityChange struct {
	Path string `json:"path"`
	// Before is the old value, decoded as JSON.
	Before any `json:"before"`
	// After is the new value, decoded as JSON.
	After any `json:"after"`
}

// AccountActivityEvent is the merchant view of one audit event. Operator-internal actions are not listed.
type AccountActivityEvent struct {
	ID         string    `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
	// Action is the action name, for example "payment_link.create".
	Action      string                  `json:"action"`
	Category    ActivityCategory        `json:"category"`
	Outcome     ActivityOutcome         `json:"outcome"`
	Severity    ActivitySeverity        `json:"severity"`
	Description string                  `json:"description"`
	Actor       AccountActivityActor    `json:"actor"`
	Resource    AccountActivityResource `json:"resource"`
	// Target is nil when the event has none.
	Target     *AccountActivityTarget `json:"target"`
	Permission *string                `json:"permission"`
	Reason     *string                `json:"reason"`
	// Changes is nil when the event records none.
	Changes   []AccountActivityChange `json:"changes"`
	RequestID *string                 `json:"request_id"`
}

// AccountActivityPage is one cursor page of the activity feed. Pass NextCursor as StartingAfter to continue; nil
// means no more entries.
type AccountActivityPage struct {
	Entries    []AccountActivityEvent `json:"entries"`
	NextCursor *string                `json:"next_cursor"`
}

// HasMore reports whether a later page exists.
func (p *AccountActivityPage) HasMore() bool {
	return p != nil && p.NextCursor != nil && *p.NextCursor != ""
}

// AccountActivityListParams filters the activity feed.
type AccountActivityListParams struct {
	// Action is an exact action name, for example "payment_link.create".
	Action       *string `query:"action"`
	ResourceType *string `query:"resource_type"`
	ResourceID   *string `query:"resource_id"`
	// From returns events at or after this time. Sent as RFC 3339 in UTC.
	From *time.Time `query:"from"`
	// To returns events up to this time. Sent as RFC 3339 in UTC.
	To *time.Time `query:"to"`
	// StartingAfter is the NextCursor of the previous page: a decimal string.
	StartingAfter *string `query:"starting_after"`
	// Limit is 1 to 100. The API default is 50.
	Limit *int `query:"limit"`
	// ActorType matches any of these types (1 to 8). Sent comma-separated.
	ActorType []ActivityActorType `query:"actor_type"`
	// ActorID is one actor, for example an API key id (1 to 200 characters).
	ActorID *string `query:"actor_id"`
}

func (p *AccountActivityListParams) validate(v *validation) {
	for _, field := range []struct {
		path  string
		value *string
	}{{"action", p.Action}, {"resource_type", p.ResourceType}, {"resource_id", p.ResourceID}} {
		if field.value != nil && *field.value == "" {
			v.add(field.path, "must not be empty")
		}
	}
	if p.StartingAfter != nil {
		if _, err := strconv.ParseUint(*p.StartingAfter, 10, 64); err != nil {
			v.add("starting_after", "must be a cursor from next_cursor (a decimal string)")
		}
	}
	accountLimit(v, p.Limit)
	if p.ActorType != nil && (len(p.ActorType) < 1 || len(p.ActorType) > len(activityActorTypes)) {
		v.add("actor_type", "must hold 1 to 8 actor types")
	}
	for i, actorType := range p.ActorType {
		v.required(indexPath("actor_type", i, ""), string(actorType))
		v.oneOf(indexPath("actor_type", i, ""), string(actorType), activityActorTypes...)
	}
	if p.ActorID != nil && (*p.ActorID == "" || len(*p.ActorID) > 200) {
		v.add("actor_id", "must be 1 to 200 characters")
	}
}

func accountLimit(v *validation, limit *int) {
	if limit != nil && (*limit < 1 || *limit > 100) {
		v.add("limit", "must be between 1 and 100")
	}
}

// AccountService reads and changes the merchant account.
type AccountService struct {
	b *backend
	// Settings reads and changes the account settings.
	Settings *AccountSettingsService
	// Activity reads the account audit feed.
	Activity *AccountActivityService
}

func newAccountService(b *backend) *AccountService {
	return &AccountService{b: b, Settings: &AccountSettingsService{b: b}, Activity: &AccountActivityService{b: b}}
}

// Get returns an account.
func (s *AccountService) Get(ctx context.Context, accountID string, opts ...RequestOption) (*Account, error) {
	return call[Account](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "accounts", accountID}}, opts)
}

// Update changes an account with PUT, but every field is optional: fields left out keep their value.
func (s *AccountService) Update(ctx context.Context, accountID string, params *AccountUpdateParams, opts ...RequestOption) (*Account, error) {
	if params == nil {
		params = &AccountUpdateParams{}
	}
	return call[Account](ctx, s.b, &request{
		method: http.MethodPut, segments: []string{"v1", "accounts", accountID},
		body: params, params: params, label: "account.update params",
	}, opts)
}

// Delete deletes a sandbox account. It needs a sandbox key (sk_test_) of that account with the
// account:sandbox delete permission; a live account answers 403 "Live accounts cannot be deleted".
func (s *AccountService) Delete(ctx context.Context, accountID string, opts ...RequestOption) error {
	return callVoid(ctx, s.b, &request{method: http.MethodDelete, segments: []string{"v1", "accounts", accountID}}, opts)
}

// AccountSettingsService reads and changes the settings of an account.
type AccountSettingsService struct{ b *backend }

// Get returns every setting with its effective value, default and constraints for the active mode (live or sandbox).
func (s *AccountSettingsService) Get(ctx context.Context, accountID string, opts ...RequestOption) (*AccountSettings, error) {
	return call[AccountSettings](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "accounts", accountID, "settings"}}, opts)
}

// Update changes settings, all or nothing, and returns every setting. A secret key cannot change sensitive settings
// ([SensitiveSettingKeys]); such a change is refused before the request. Invalid values fail with 400, a stale
// Expected entry with 409 "setting_conflict".
func (s *AccountSettingsService) Update(ctx context.Context, accountID string, params *AccountSettingsUpdateParams, opts ...RequestOption) (*AccountSettings, error) {
	if params == nil {
		params = &AccountSettingsUpdateParams{}
	}
	return call[AccountSettings](ctx, s.b, &request{
		method: http.MethodPatch, segments: []string{"v1", "accounts", accountID, "settings"},
		body: params, params: params, label: "account.settings.update params",
	}, opts)
}

// Audit returns one page of the settings audit log, newest first, as a plain list. Pass the ID of the last entry as
// StartingAfter to read the next page. params may be nil.
func (s *AccountSettingsService) Audit(ctx context.Context, accountID string, params *AccountSettingsAuditParams, opts ...RequestOption) ([]SettingsAuditEntry, error) {
	return callList[SettingsAuditEntry](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "accounts", accountID, "settings", "audit"},
		query: params, params: params, label: "account.settings.audit params",
	}, opts)
}

// AuditAutoPaging iterates over every settings audit entry from the cursor params selects, newest first, fetching
// pages as needed. It stops after a page that is shorter than the page size (50 unless Limit is set).
func (s *AccountSettingsService) AuditAutoPaging(ctx context.Context, accountID string, params *AccountSettingsAuditParams, opts ...RequestOption) iter.Seq2[SettingsAuditEntry, error] {
	return func(yield func(SettingsAuditEntry, error) bool) {
		next := AccountSettingsAuditParams{}
		if params != nil {
			next = *params
		}
		pageSize := 50
		if next.Limit != nil {
			pageSize = *next.Limit
		}
		for {
			entries, err := s.Audit(ctx, accountID, &next, opts...)
			if err != nil {
				yield(SettingsAuditEntry{}, err)
				return
			}
			for _, entry := range entries {
				if !yield(entry, nil) {
					return
				}
			}
			if len(entries) == 0 || len(entries) < pageSize {
				return
			}
			last := entries[len(entries)-1].ID
			next.StartingAfter = &last
		}
	}
}

// AccountActivityService reads the audit feed of an account.
type AccountActivityService struct{ b *backend }

// List returns one cursor page of the feed, newest first. Pass NextCursor as StartingAfter to read the next page.
// params may be nil.
func (s *AccountActivityService) List(ctx context.Context, accountID string, params *AccountActivityListParams, opts ...RequestOption) (*AccountActivityPage, error) {
	page, err := call[AccountActivityPage](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "accounts", accountID, "activity"},
		query: params, params: params, label: "account.activity.list params",
	}, opts)
	if err != nil {
		return nil, err
	}
	if page.Entries == nil {
		page.Entries = []AccountActivityEvent{}
	}
	return page, nil
}

// ListAutoPaging iterates over every event from the cursor params selects, newest first, following NextCursor.
func (s *AccountActivityService) ListAutoPaging(ctx context.Context, accountID string, params *AccountActivityListParams, opts ...RequestOption) iter.Seq2[AccountActivityEvent, error] {
	return func(yield func(AccountActivityEvent, error) bool) {
		next := AccountActivityListParams{}
		if params != nil {
			next = *params
			next.ActorType = slices.Clone(params.ActorType)
		}
		for {
			page, err := s.List(ctx, accountID, &next, opts...)
			if err != nil {
				yield(AccountActivityEvent{}, err)
				return
			}
			for _, event := range page.Entries {
				if !yield(event, nil) {
					return
				}
			}
			if !page.HasMore() || len(page.Entries) == 0 {
				return
			}
			cursor := *page.NextCursor
			next.StartingAfter = &cursor
		}
	}
}

// Get returns one activity event.
func (s *AccountActivityService) Get(ctx context.Context, accountID, eventID string, opts ...RequestOption) (*AccountActivityEvent, error) {
	return call[AccountActivityEvent](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "accounts", accountID, "activity", eventID},
	}, opts)
}
