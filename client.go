package hsrcpay

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Defaults of a new client.
const (
	DefaultBaseURL    = "https://api.hsrcpay.com"
	DefaultTimeout    = 30 * time.Second
	DefaultMaxRetries = 2
	DefaultRetryDelay = 500 * time.Millisecond
)

// Client calls the HSRCPay API with a secret key (sk_live_... or sk_test_...). It is safe for concurrent use and
// should be reused. A test key works in the sandbox; there is no separate environment option.
type Client struct {
	// Payments
	Payments               *PaymentsService
	Charges                *ChargesService
	Refunds                *RefundsService
	Disputes               *DisputesService
	Transactions           *TransactionsService
	RoutingPlans           *RoutingPlansService
	RoutingPolicy          *RoutingPolicyService
	PaymentMethods         *PaymentMethodsService
	PaymentProviders       *PaymentProvidersService
	PaymentProviderConfigs *PaymentProviderConfigsService
	// Customers and catalog
	Customers        *CustomersService
	Wallets          *WalletsService
	WalletGiftCodes  *WalletGiftCodesService
	Products         *ProductsService
	Prices           *PricesService
	CheckoutSessions *CheckoutSessionsService
	PaymentLinks     *PaymentLinksService
	// Billing
	Subscriptions   *SubscriptionsService
	Invoices        *InvoicesService
	BillingSettings *BillingSettingsService
	Features        *FeaturesService
	Entitlements    *EntitlementsService
	Meters          *MetersService
	MeterEvents     *MeterEventsService
	// Account
	Account  *AccountService
	Webhooks *WebhooksService
	Reports  *ReportsService
	Search   *SearchService
}

// PublicClient calls the API with a publishable key (pk_live_... or pk_test_...). The API limits such a key to the
// hosted checkout flow, so this client exposes exactly that: read a checkout session by its token, set the
// customer-entered amount, pick a wallet, prepare the payment, then read or confirm it. Everything else needs a secret key on
// your server.
type PublicClient struct {
	CheckoutSessions *PublicCheckoutSessionsService
	Payments         *PublicPaymentsService
}

// Option configures a client.
type Option func(*settings)

type settings struct {
	baseURL    string
	httpClient *http.Client
	timeout    time.Duration
	maxRetries int
	retryDelay time.Duration
	appInfo    string
	jitter     func() float64
	sleep      func(ctx context.Context, d time.Duration) error
}

// WithBaseURL points the client at another API origin, for example a local mock server.
func WithBaseURL(baseURL string) Option {
	return func(s *settings) { s.baseURL = baseURL }
}

// WithHTTPClient sets the http.Client used for every request, for example to add a proxy or tracing transport.
// Its own Timeout should be zero or longer than the SDK timeout.
func WithHTTPClient(client *http.Client) Option {
	return func(s *settings) { s.httpClient = client }
}

// WithDefaultTimeout limits each attempt of every call. Default 30s.
func WithDefaultTimeout(d time.Duration) Option {
	return func(s *settings) { s.timeout = d }
}

// WithDefaultMaxRetries sets how often a failed call that is safe to repeat is retried. Default 2.
func WithDefaultMaxRetries(n int) Option {
	return func(s *settings) { s.maxRetries = n }
}

// WithRetryDelay sets the base delay of the exponential backoff. Default 500ms.
func WithRetryDelay(d time.Duration) Option {
	return func(s *settings) { s.retryDelay = d }
}

// WithAppInfo appends your application name and version to the User-Agent, for example "my-shop/1.2.0".
func WithAppInfo(info string) Option {
	return func(s *settings) { s.appInfo = info }
}

// withRetryClock replaces the jitter and sleep of the retry loop. Tests use it to stay deterministic and fast.
func withRetryClock(jitter func() float64, sleep func(ctx context.Context, d time.Duration) error) Option {
	return func(s *settings) {
		s.jitter = jitter
		s.sleep = sleep
	}
}

// NewClient returns a client for a secret key. It fails when the key is missing or is a publishable key.
func NewClient(apiKey string, opts ...Option) (*Client, error) {
	b, err := newBackend(apiKey, KeyKindSecret, opts)
	if err != nil {
		return nil, err
	}
	return &Client{
		Payments:               newPaymentsService(b),
		Charges:                newChargesService(b),
		Refunds:                newRefundsService(b),
		Disputes:               newDisputesService(b),
		Transactions:           newTransactionsService(b),
		RoutingPlans:           newRoutingPlansService(b),
		RoutingPolicy:          newRoutingPolicyService(b),
		PaymentMethods:         newPaymentMethodsService(b),
		PaymentProviders:       newPaymentProvidersService(b),
		PaymentProviderConfigs: newPaymentProviderConfigsService(b),
		Customers:              newCustomersService(b),
		Wallets:                newWalletsService(b),
		WalletGiftCodes:        newWalletGiftCodesService(b),
		Products:               newProductsService(b),
		Prices:                 newPricesService(b),
		CheckoutSessions:       newCheckoutSessionsService(b),
		PaymentLinks:           newPaymentLinksService(b),
		Subscriptions:          newSubscriptionsService(b),
		Invoices:               newInvoicesService(b),
		BillingSettings:        newBillingSettingsService(b),
		Features:               newFeaturesService(b),
		Entitlements:           newEntitlementsService(b),
		Meters:                 newMetersService(b),
		MeterEvents:            newMeterEventsService(b),
		Account:                newAccountService(b),
		Webhooks:               newWebhooksService(b),
		Reports:                newReportsService(b),
		Search:                 newSearchService(b),
	}, nil
}

// NewPublicClient returns a client for a publishable key. It fails when the key is missing or is a secret key:
// never ship a secret key to a browser or an app.
func NewPublicClient(publishableKey string, opts ...Option) (*PublicClient, error) {
	b, err := newBackend(publishableKey, KeyKindPublishable, opts)
	if err != nil {
		return nil, err
	}
	return &PublicClient{
		CheckoutSessions: newPublicCheckoutSessionsService(b),
		Payments:         newPublicPaymentsService(b),
	}, nil
}

func newBackend(apiKey string, expected KeyKind, opts []Option) (*backend, error) {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return nil, errors.New("hsrcpay: an API key is required")
	}
	kind := DetectKeyKind(key)
	switch expected {
	case KeyKindSecret:
		if kind == KeyKindPublishable {
			return nil, errors.New("hsrcpay: NewClient needs a secret key (sk_...); this is a publishable key, use NewPublicClient")
		}
		if kind != KeyKindSecret {
			return nil, errors.New("hsrcpay: NewClient needs a secret API key (sk_live_... or sk_test_...)")
		}
	case KeyKindPublishable:
		if kind == KeyKindSecret {
			return nil, errors.New("hsrcpay: NewPublicClient needs a publishable key (pk_...); never use a secret key (sk_...) in client-side code")
		}
		if kind != KeyKindPublishable {
			return nil, errors.New("hsrcpay: NewPublicClient needs a publishable API key (pk_live_... or pk_test_...)")
		}
	}

	s := settings{
		baseURL:    DefaultBaseURL,
		timeout:    DefaultTimeout,
		maxRetries: DefaultMaxRetries,
		retryDelay: DefaultRetryDelay,
		jitter:     rand.Float64,
		sleep:      sleepContext,
	}
	for _, opt := range opts {
		opt(&s)
	}
	if s.timeout <= 0 {
		return nil, errors.New("hsrcpay: the timeout must be positive")
	}
	if s.maxRetries < 0 {
		return nil, errors.New("hsrcpay: max retries must not be negative")
	}
	if s.retryDelay < 0 {
		return nil, errors.New("hsrcpay: the retry delay must not be negative")
	}
	parsed, err := url.Parse(s.baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("hsrcpay: the base URL must be an absolute http or https URL")
	}
	httpClient := s.httpClient
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	userAgent := "hsrcpay-go/" + Version
	if s.appInfo != "" {
		userAgent += " " + s.appInfo
	}
	return &backend{
		apiKey:     key,
		baseURL:    strings.TrimSuffix(parsed.Scheme+"://"+parsed.Host+parsed.EscapedPath(), "/"),
		httpClient: httpClient,
		userAgent:  userAgent,
		timeout:    s.timeout,
		maxRetries: s.maxRetries,
		retryDelay: s.retryDelay,
		jitter:     s.jitter,
		sleep:      s.sleep,
	}, nil
}
