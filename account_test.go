package hsrcpay

import (
	"testing"
	"time"
)

const accountFixture = `{
  "object": "account", "id": "acc_1", "workspace_id": null, "name": "Acme", "country": "TR", "currency": "TRY",
  "timezone": "Europe/Istanbul", "prod_account_id": null, "deleted": false, "metadata": {"tier": "gold"},
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const accountSettingsFixture = `{
  "object": "account_settings", "mode": "sandbox",
  "settings": [
    {"key": "currencies.default", "group": "currencies", "type": "enum", "label": "Default currency",
     "description": "Currency used by payments created without an explicit currency.", "value": "TRY",
     "default": "TRY", "is_overridden": false, "schema": {"options": ["USD", "TRY", "EUR", "GBP"]},
     "ceiling": null, "sensitive": false, "updated_at": null, "updated_by": null},
    {"key": "card_data.cache_ttl", "group": "card_data", "type": "duration", "label": "Card data cache duration",
     "description": "", "value": 600, "default": 600, "is_overridden": true,
     "schema": {"min": 60, "max": 900, "step": 60, "unit": "s"}, "ceiling": 900, "sensitive": true,
     "updated_at": "2026-01-02T00:00:00.000Z", "updated_by": "usr_1", "hints": {"note": "x"}}
  ]
}`

const settingsAuditEntryFixture = `{
  "object": "account_audit_log", "id": "aud_1", "account_id": "acc_1", "actor_type": "user", "actor_id": "usr_1",
  "action": "settings.updated", "resource_type": "account_setting", "resource_id": "currencies.default",
  "scope_type": "account", "scope_id": "", "before": "USD", "after": "TRY", "request_id": null,
  "created_at": "2026-01-01T00:00:00.000Z"
}`

const activityEventFixture = `{
  "id": "evt_1", "occurred_at": "2026-01-01T00:00:00.000Z", "action": "payment_link.create", "category": "CHANGE",
  "outcome": "SUCCESS", "severity": "INFO", "description": "Created payment link pl_1",
  "actor": {"type": "API_KEY", "id": "ski_1", "label": "Server key"},
  "resource": {"type": "payment_link", "id": "pl_1", "label": null},
  "target": null, "permission": "payment:link:create", "reason": null,
  "changes": [{"path": "name", "before": null, "after": "Pro"}], "request_id": null
}`

func TestAccountGetUpdateDelete(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, accountFixture)), okReply(mustJSON(t, accountFixture)), okReply(nil))
	client, _ := newTestClient(t, m)

	account, err := client.Account.Get(ctx(), "acc_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/accounts/acc_1", map[string]string{})
	if account.Country != AccountCountryTR || account.WorkspaceID != nil || account.Metadata["tier"] != "gold" || account.Object != "account" {
		t.Fatalf("account %+v", account)
	}

	if _, err := client.Account.Update(ctx(), "acc_1", &AccountUpdateParams{
		Name: String("Acme 2"), Timezone: Ptr(AccountTimezoneUTC), Currency: Ptr(CurrencyEUR),
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PUT", "/v1/accounts/acc_1", map[string]string{})
	if body := m.Last().JSON(t); len(body) != 3 || body["timezone"] != "UTC" || body["currency"] != "EUR" {
		t.Fatalf("body %v", body)
	}

	if err := client.Account.Delete(ctx(), "acc_test_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/accounts/acc_test_1", map[string]string{})
}

func TestAccountUpdateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Account.Update(ctx(), "acc_1", &AccountUpdateParams{
		Country: Ptr(AccountCountry("DE")), Currency: Ptr(Currency("JPY")), Timezone: Ptr(AccountTimezone("Mars/Base")),
	})
	paymentMethodsExpectIssues(t, m, err, "country", "currency", "timezone")
}

func TestAccountSettings(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, accountSettingsFixture)), okReply(mustJSON(t, accountSettingsFixture)))
	client, _ := newTestClient(t, m)

	settings, err := client.Account.Settings.Get(ctx(), "acc_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/accounts/acc_1/settings", map[string]string{})
	ttl := settings.Settings[1]
	if settings.Mode != AccountSettingsModeSandbox || ttl.Value != float64(600) || *ttl.Schema.Max != 900 || *ttl.Ceiling != 900 || !ttl.Sensitive {
		t.Fatalf("settings %+v", settings)
	}
	if settings.Settings[0].UpdatedAt != nil || !ttl.UpdatedAt.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) || settings.Settings[0].Schema.Options[1] != "TRY" {
		t.Fatalf("settings %+v", settings.Settings)
	}

	if _, err := client.Account.Settings.Update(ctx(), "acc_1", &AccountSettingsUpdateParams{
		Changes:  map[string]any{"currencies.default": "USD", "routing.max_candidates": nil},
		Expected: map[string]*string{"currencies.default": nil},
	}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/accounts/acc_1/settings", map[string]string{})
	body := m.Last().JSON(t)
	changes := body["changes"].(map[string]any)
	if value, sent := changes["routing.max_candidates"]; !sent || value != nil || changes["currencies.default"] != "USD" {
		t.Fatalf("a nil change is sent as null to reset the key: %v", body)
	}
	if expected := body["expected"].(map[string]any); expected["currencies.default"] != nil {
		t.Fatalf("expected %v", expected)
	}
}

func TestAccountSettingsUpdateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Account.Settings.Update(ctx(), "acc_1", &AccountSettingsUpdateParams{Changes: map[string]any{"card_data.cache_ttl": 60}})
	paymentMethodsExpectIssues(t, m, err, "changes.card_data.cache_ttl")
	_, err = client.Account.Settings.Update(ctx(), "acc_1", nil)
	paymentMethodsExpectIssues(t, m, err, "changes")
	_, err = client.Account.Settings.Audit(ctx(), "acc_1", &AccountSettingsAuditParams{Limit: Int(101)})
	paymentMethodsExpectIssues(t, m, err, "limit")
}

func TestAccountSettingsAudit(t *testing.T) {
	second := mustJSON(t, settingsAuditEntryFixture)
	second["id"] = "aud_2"
	second["action"] = "settings.reset"
	m := newMockServer(t,
		okReply([]any{mustJSON(t, settingsAuditEntryFixture)}),
		okReply([]any{mustJSON(t, settingsAuditEntryFixture), second}),
		okReply([]any{second}),
	)
	client, _ := newTestClient(t, m)

	entries, err := client.Account.Settings.Audit(ctx(), "acc_1", &AccountSettingsAuditParams{Key: String("currencies.default"), Limit: Int(2)})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/accounts/acc_1/settings/audit", map[string]string{"key": "currencies.default", "limit": "2"})
	if entries[0].Action != SettingsAuditActionUpdated || entries[0].ActorType != SettingsAuditActorTypeUser || entries[0].Before != "USD" {
		t.Fatalf("entry %+v", entries[0])
	}

	var ids []string
	for entry, err := range client.Account.Settings.AuditAutoPaging(ctx(), "acc_1", &AccountSettingsAuditParams{Limit: Int(2)}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, entry.ID)
	}
	calls := m.Calls()
	if len(ids) != 3 || ids[2] != "aud_2" || len(calls) != 3 || calls[2].Query["starting_after"] != "aud_2" {
		t.Fatalf("ids %v, calls %d, last query %v", ids, len(calls), calls[len(calls)-1].Query)
	}
}

func TestAccountActivity(t *testing.T) {
	m := newMockServer(t,
		okReply(map[string]any{"entries": []any{mustJSON(t, activityEventFixture)}, "next_cursor": "41"}),
		okReply(mustJSON(t, activityEventFixture)),
	)
	client, _ := newTestClient(t, m)

	page, err := client.Account.Activity.List(ctx(), "acc_1", &AccountActivityListParams{
		Action:    String("payment_link.create"),
		From:      Ptr(time.Date(2026, 1, 1, 3, 0, 0, 0, time.FixedZone("TRT", 3*3600))),
		ActorType: []ActivityActorType{ActivityActorTypeAPIKey, ActivityActorTypePublishableKey},
		Limit:     Int(10),
	})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/accounts/acc_1/activity", map[string]string{
		"action": "payment_link.create", "from": "2026-01-01T00:00:00Z", "actor_type": "API_KEY,PUBLISHABLE_KEY", "limit": "10",
	})
	event := page.Entries[0]
	if !page.HasMore() || *page.NextCursor != "41" || event.Actor.Type != ActivityActorTypeAPIKey || *event.Actor.ID != "ski_1" {
		t.Fatalf("page %+v", page)
	}
	if event.Target != nil || event.Changes[0].After != "Pro" || event.Resource.Label != nil || event.Category != ActivityCategoryChange {
		t.Fatalf("event %+v", event)
	}

	if _, err := client.Account.Activity.Get(ctx(), "acc_1", "evt_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/accounts/acc_1/activity/evt_1", map[string]string{})
}

func TestAccountActivityListAutoPaging(t *testing.T) {
	second := mustJSON(t, activityEventFixture)
	second["id"] = "evt_2"
	m := newMockServer(t,
		okReply(map[string]any{"entries": []any{mustJSON(t, activityEventFixture)}, "next_cursor": "41"}),
		okReply(map[string]any{"entries": []any{second}, "next_cursor": nil}),
	)
	client, _ := newTestClient(t, m)
	var ids []string
	for event, err := range client.Account.Activity.ListAutoPaging(ctx(), "acc_1", &AccountActivityListParams{Limit: Int(1)}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, event.ID)
	}
	calls := m.Calls()
	if len(ids) != 2 || ids[1] != "evt_2" || len(calls) != 2 {
		t.Fatalf("ids %v, calls %d", ids, len(calls))
	}
	if _, sent := calls[0].Query["starting_after"]; sent || calls[1].Query["starting_after"] != "41" || calls[1].Query["limit"] != "1" {
		t.Fatalf("queries %v / %v", calls[0].Query, calls[1].Query)
	}
}

func TestAccountActivityAutoPagingStopsOnError(t *testing.T) {
	m := newMockServer(t, errReply(404, "Account not found", nil))
	client, _ := newTestClient(t, m)
	count := 0
	for _, err := range client.Account.Activity.ListAutoPaging(ctx(), "acc_x", nil) {
		count++
		if err == nil {
			t.Fatal("want the error")
		}
	}
	if count != 1 {
		t.Fatalf("the error is yielded once, got %d", count)
	}
}

func TestAccountActivityValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Account.Activity.List(ctx(), "acc_1", &AccountActivityListParams{
		StartingAfter: String("evt_1"), Limit: Int(0), ActorType: []ActivityActorType{"ROBOT"}, ActorID: String(""), ResourceType: String(""),
	})
	paymentMethodsExpectIssues(t, m, err, "starting_after", "limit", "actor_type.0", "actor_id", "resource_type")
	_, err = client.Account.Activity.List(ctx(), "acc_1", &AccountActivityListParams{ActorType: []ActivityActorType{}})
	paymentMethodsExpectIssues(t, m, err, "actor_type")
}
