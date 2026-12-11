package hsrcpay

import "testing"

func TestRoutingPlans(t *testing.T) {
	expanded := mustJSON(t, routingPlanFixture)
	expanded["charges"] = []any{mustJSON(t, chargeFixture)}
	expanded["payment"] = mustJSON(t, `{"object": "payment", "id": "pay_1", "account_id": "acc_1", "customer_id": null,
	  "amount": 2500, "currency": "TRY", "status": "SUCCEEDED", "metadata": {}, "created_at": "2026-01-01T00:00:00.000Z",
	  "updated_at": "2026-01-01T00:00:00.000Z", "checkout_session_id": null, "installments": null, "routing_origin": "POLICY"}`)
	legacy := mustJSON(t, routingPlanFixture)
	legacy["candidates"] = map[string]any{"old": true}
	m := newMockServer(t,
		okReply(expanded),
		pageReply([]any{legacy}, map[string]int{"total": 2, "pages": 2, "limit": 1}),
		pageReply([]any{mustJSON(t, routingPlanFixture)}, map[string]int{"total": 2, "pages": 2, "limit": 1, "page": 2}),
	)
	client, _ := newTestClient(t, m)

	plan, err := client.RoutingPlans.Get(ctx(), "rp_1", &RoutingPlanRetrieveParams{IncludeCharges: true, IncludePayment: true})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/routing-plans/rp_1", map[string]string{"include_charges": "true", "include_payment": "true"})
	if plan.ID != "rp_1" || plan.RoutingOrigin != RoutingOriginPolicy || len(plan.Charges) != 1 || plan.Payment.Status != PaymentStatusSucceeded {
		t.Fatalf("plan %+v", plan)
	}
	steps, err := plan.Steps()
	if err != nil || len(steps) != 2 || steps[0].CustomerAction != ChargeCustomerActionThreeDs || *steps[0].EstimatedCostMinor != "75" || steps[0].Installments != nil {
		t.Fatalf("steps %+v %v", steps, err)
	}
	rejected, err := plan.RejectedConfigs()
	if err != nil || len(rejected) != 1 || rejected[0].Reason != "currency_unsupported" {
		t.Fatalf("rejected %+v %v", rejected, err)
	}

	var plans []RoutingPlan
	for p, err := range client.RoutingPlans.ListAutoPaging(ctx(), &RoutingPlanListParams{AccountID: String("acc_1"), IncludeAttempts: true, PageParams: PageParams{Limit: Int(1)}}) {
		if err != nil {
			t.Fatal(err)
		}
		plans = append(plans, p)
	}
	expectCall(t, m.Last(), "GET", "/v1/routing-plans", map[string]string{"account_id": "acc_1", "include_attempts": "true", "limit": "1", "page": "2"})
	if len(plans) != 2 {
		t.Fatalf("plans %d", len(plans))
	}
	if _, err := plans[0].Steps(); err == nil {
		t.Fatal("a plan in an older shape decodes, but its steps do not")
	}

	_, err = client.RoutingPlans.List(ctx(), &RoutingPlanListParams{PageParams: PageParams{Limit: Int(0)}})
	expectIssues(t, err, "limit")
}
