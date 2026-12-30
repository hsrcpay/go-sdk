# Changelog

## [1.0.0-rc.6](https://github.com/hsrcpay/go-sdk/compare/v1.0.0-rc.5...v1.0.0-rc.6) (2026-12-30)


### Features

* unknown outcomes, longer payment timeouts and the current API ([#15](https://github.com/hsrcpay/go-sdk/issues/15)) ([c991ee2](https://github.com/hsrcpay/go-sdk/commit/c991ee2d9eb7c56e8944b50f085a8f2d6b91ddd1))

## [1.0.0-rc.5](https://github.com/hsrcpay/go-sdk/compare/v1.0.0-rc.4...v1.0.0-rc.5) (2026-12-28)


### ⚠ BREAKING CHANGES

* the actor type of a connector is CONNECTOR ([#12](https://github.com/hsrcpay/go-sdk/issues/12))

### Features

* the actor type of a connector is CONNECTOR ([#12](https://github.com/hsrcpay/go-sdk/issues/12)) ([fcd892c](https://github.com/hsrcpay/go-sdk/commit/fcd892cbf2a0eb610f0f2473dac82e16c8439435))

## [1.0.0-rc.4](https://github.com/hsrcpay/go-sdk/compare/v1.0.0-rc.3...v1.0.0-rc.4) (2026-12-26)


### ⚠ BREAKING CHANGES

* (1) amounts on CheckoutSessions.UpdateAmount, customer credits, pending invoice items and invoice lines are int64 in minor units, not any; (2) payment link amounts are strings of digits, such as "2900"; (3) IncludeStats and IncludeArchived are bool pointers; (4) Guest and HasActiveSubscription are BooleanText, which also replaces RetrievePaymentProviderParamsSandboxMode; (5) a query flag set to false is sent as false, leave it nil to send nothing; (6) Address, City, State and Zip are gone from UpdateCustomerParams, use Customers.Addresses; (7) Name, Phone and Country in UpdateCustomerParams are Nullable, so they can be cleared; (8) BillingCycleAnchor, PeriodStart and PeriodEnd are ISO 8601 text with Z or a UTC offset; (9) preferences.card has its own type on Payments.Confirm, with a required Authentication; (10) nested params are checked before a request is sent; (11) Account.Update returns AccountUpdateResult, without the requirement fields.

### Features

* follow the current API, with account requirements and card lookup ([#10](https://github.com/hsrcpay/go-sdk/issues/10)) ([1e69bb5](https://github.com/hsrcpay/go-sdk/commit/1e69bb50479709f59fe06675590c53cd47df7837))
* regenerate from the HSRCPay API 2026-12-19 ([7eb797b](https://github.com/hsrcpay/go-sdk/commit/7eb797b0944a550974ae3382adcc347335ef8918))
* regenerate from the HSRCPay API 2026-12-19 ([4774a44](https://github.com/hsrcpay/go-sdk/commit/4774a4457df4c8bfa88123560a3e86c0967fc72f))

## [1.0.0-rc.3](https://github.com/hsrcpay/go-sdk/compare/v1.0.0-rc.2...v1.0.0-rc.3) (2026-12-22)


### ⚠ BREAKING CHANGES

* names and signatures change. UPGRADING.md lists each one.

### Features

* generate the SDK from the OpenAPI document with sdkgen ([#6](https://github.com/hsrcpay/go-sdk/issues/6)) ([b923582](https://github.com/hsrcpay/go-sdk/commit/b923582784c95d127f763f099051675b50b6048f))

## [1.0.0-rc.2](https://github.com/hsrcpay/go-sdk/compare/v1.0.0-rc.1...v1.0.0-rc.2) (2026-12-11)


### Documentation

* add the pkg.go.dev package guide and runnable examples ([#3](https://github.com/hsrcpay/go-sdk/issues/3)) ([1271a14](https://github.com/hsrcpay/go-sdk/commit/1271a14c7ccfe6138eed26daa6ffcc018fa98b54))

## 1.0.0-rc.1 (2026-12-11)


### Features

* add the HSRCPay Go SDK ([624025d](https://github.com/hsrcpay/go-sdk/commit/624025db6fe12329681a61505943fb35a5d6c290))
