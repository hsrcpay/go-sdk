package hsrcpay

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

// endpoint is one row of testdata/endpoints.json: a call and the request the API must receive. The same table
// checks every generated server SDK.
type endpoint struct {
	ID     string              `json:"id"`
	Call   string              `json:"call"`
	IDs    []string            `json:"ids"`
	Method string              `json:"method"`
	Path   string              `json:"path"`
	Query  map[string][]string `json:"query"`
	Body   json.RawMessage     `json:"body"`
}

// unionParams holds the params that contain a union: an interface cannot be decoded from the table's JSON.
var unionParams = map[string]any{
	"payments.confirm":       &ConfirmPaymentParams{PaymentMethod: SavedPaymentMethod{ID: "pm_1"}},
	"payment_methods.create": CreatePaymentMethodParamsWallet{Brand: WalletBrandCashAppPay, AccountID: Ptr("acc_1")},
	"products.features.set": &SetProductFeatureParams{
		AccountID: Ptr("acc_1"), Value: CreateEntitlementGrantParamsValueCapacity{Limit: Ptr[float64](5)},
	},
	"customers.entitlements.grants.create": &CreateEntitlementGrantParams{
		AccountID: Ptr("acc_1"), FeatureID: "ft_1", Value: CreateEntitlementGrantParamsValueBoolean{},
	},
}

func readEndpoints(t *testing.T) []endpoint {
	t.Helper()
	raw, err := os.ReadFile("testdata/endpoints.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []endpoint
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func plainName(name string) string { return strings.ToLower(strings.ReplaceAll(name, "_", "")) }

// methodOf finds the method of a dotted call such as "wallets.auto_top_up.update".
func methodOf(t *testing.T, client any, call string) reflect.Value {
	t.Helper()
	node := reflect.ValueOf(client)
	parts := strings.Split(call, ".")
	for _, part := range parts[:len(parts)-1] {
		node = node.Elem().FieldByNameFunc(func(name string) bool { return plainName(name) == plainName(part) })
		if !node.IsValid() {
			t.Fatalf("%s: no service %q", call, part)
		}
	}
	for i := range node.NumMethod() {
		if plainName(node.Type().Method(i).Name) == plainName(parts[len(parts)-1]) {
			return node.Method(i)
		}
	}
	t.Fatalf("%s: no such method", call)
	return reflect.Value{}
}

// setQuery fills the query fields of a params struct, which carry no JSON name.
func setQuery(t *testing.T, params reflect.Value, query map[string][]string) {
	t.Helper()
	for name, values := range query {
		field := params.Elem().FieldByNameFunc(func(f string) bool { return plainName(f) == plainName(name) })
		if !field.IsValid() {
			t.Fatalf("no query field for %q in %s", name, params.Type())
		}
		text, _ := json.Marshal(values[0])
		many, _ := json.Marshal(values)
		for _, raw := range []string{string(text), string(many), values[0]} {
			if json.Unmarshal([]byte(raw), field.Addr().Interface()) == nil {
				break
			}
		}
		if field.Kind() == reflect.Interface && len(values) > 1 {
			field.Set(reflect.ValueOf(values))
		}
	}
}

func TestEveryEndpoint(t *testing.T) {
	for _, row := range readEndpoints(t) {
		t.Run(row.ID, func(t *testing.T) {
			m := newMockServer(t, reply{status: 200, body: `{"data":null}`})
			method := methodOf(t, newTestClient(t, m), row.Call)
			args := []reflect.Value{reflect.ValueOf(context.Background())}
			ids := row.IDs
			for i := 1; i < method.Type().NumIn()-1; i++ {
				kind := method.Type().In(i)
				if kind.Kind() == reflect.String {
					args = append(args, reflect.ValueOf(ids[0]).Convert(kind))
					ids = ids[1:]
					continue
				}
				if union, ok := unionParams[row.ID]; ok {
					args = append(args, reflect.ValueOf(union))
					continue
				}
				if kind.Kind() == reflect.Interface {
					args = append(args, reflect.ValueOf(row.Body))
					row.Body, _ = json.Marshal(row.Body)
					continue
				}
				params := reflect.New(kind.Elem())
				if row.Body != nil {
					if err := json.Unmarshal(row.Body, params.Interface()); err != nil {
						t.Fatalf("params: %v", err)
					}
				}
				setQuery(t, params, row.Query)
				args = append(args, params)
			}
			results := method.Call(args)
			var invalid *ValidationError
			if err, _ := results[len(results)-1].Interface().(error); errors.As(err, &invalid) {
				t.Fatal(err)
			}

			call := m.Last()
			if call.Method != row.Method || call.Path != row.Path {
				t.Errorf("got %s %s, want %s %s", call.Method, call.Path, row.Method, row.Path)
			}
			want := row.Query
			if want == nil {
				want = map[string][]string{}
			}
			if !reflect.DeepEqual(call.AllQuery, want) {
				t.Errorf("query %v, want %v", call.AllQuery, want)
			}
			var got, expected any
			_ = json.Unmarshal(call.Body, &got)
			_ = json.Unmarshal(row.Body, &expected)
			if !reflect.DeepEqual(got, expected) {
				t.Errorf("body %s, want %s", call.Body, row.Body)
			}
		})
	}
}

// Nil params are left out or refused with an error; they never panic.
func TestNilParams(t *testing.T) {
	m := newMockServer(t, reply{status: 200, body: `{"data":null}`})
	client := newTestClient(t, m)
	for _, row := range readEndpoints(t) {
		method := methodOf(t, client, row.Call)
		args := []reflect.Value{reflect.ValueOf(context.Background())}
		for i := 1; i < method.Type().NumIn()-1; i++ {
			kind := method.Type().In(i)
			if kind.Kind() == reflect.String {
				args = append(args, reflect.ValueOf("id_1").Convert(kind))
				continue
			}
			args = append(args, reflect.Zero(kind))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s: nil params panic: %v", row.Call, p)
				}
			}()
			method.Call(args)
		}()
	}
}

func TestEveryMethodHasAnEndpointRow(t *testing.T) {
	covered := map[string]bool{}
	for _, row := range readEndpoints(t) {
		covered[plainName(row.Call)] = true
	}
	var walk func(node reflect.Value, prefix string)
	walk = func(node reflect.Value, prefix string) {
		for i := range node.NumMethod() {
			name := node.Type().Method(i).Name
			if prefix != "" && !strings.HasSuffix(name, "AutoPaging") && !covered[prefix+plainName(name)] {
				t.Errorf("%s%s is not in testdata/endpoints.json", prefix, name)
			}
		}
		for i := range node.Elem().NumField() {
			field := node.Elem().Type().Field(i)
			if field.IsExported() && field.Type.Kind() == reflect.Pointer {
				walk(node.Elem().Field(i), prefix+plainName(field.Name)+".")
			}
		}
	}
	client, err := NewClient("sk_test_1")
	if err != nil {
		t.Fatal(err)
	}
	walk(reflect.ValueOf(client), "")
}
