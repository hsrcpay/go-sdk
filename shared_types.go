package hsrcpay

// PaymentStatus is the lifecycle state of a payment.
type PaymentStatus string

// Payment statuses.
const (
	PaymentStatusCreated               PaymentStatus = "CREATED"
	PaymentStatusRequiresPaymentMethod PaymentStatus = "REQUIRES_PAYMENT_METHOD"
	PaymentStatusRequiresAction        PaymentStatus = "REQUIRES_ACTION"
	PaymentStatusProcessing            PaymentStatus = "PROCESSING"
	// PaymentStatusRequiresReview: crypto funds arrived outside the quote tolerance. Accept or refund them.
	PaymentStatusRequiresReview PaymentStatus = "REQUIRES_REVIEW"
	PaymentStatusSucceeded      PaymentStatus = "SUCCEEDED"
	PaymentStatusAuthorized     PaymentStatus = "AUTHORIZED"
	PaymentStatusCanceled       PaymentStatus = "CANCELED"
	PaymentStatusRefunded       PaymentStatus = "REFUNDED"
	PaymentStatusExpired        PaymentStatus = "EXPIRED"
)

// PriceType tells recurring prices from one-time prices.
type PriceType string

// Price types.
const (
	PriceTypeRecurring PriceType = "recurring"
	PriceTypeOneTime   PriceType = "one_time"
)

// PriceUsageType tells licensed (per seat) prices from metered (per reported usage) prices.
type PriceUsageType string

// Price usage types.
const (
	PriceUsageTypeLicensed PriceUsageType = "licensed"
	PriceUsageTypeMetered  PriceUsageType = "metered"
)
