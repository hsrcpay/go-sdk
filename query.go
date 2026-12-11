package hsrcpay

import (
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var timeType = reflect.TypeOf(time.Time{})

func isNilPointer(v any) bool {
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// encodeQuery turns params into query parameters. params is nil, url.Values, or a struct (or pointer to one) whose
// fields carry `query:"name"` tags. Embedded structs are flattened. Fields without a query tag are skipped.
//
// Nil pointers, empty strings and false are left out: the API reads query flags with JavaScript truthiness, so the
// string "false" would count as true. Every flag defaults to off, so leaving it out is how to say false. Slices are
// sent comma-separated and times as RFC 3339.
func encodeQuery(params any) (url.Values, error) {
	values := url.Values{}
	if params == nil {
		return values, nil
	}
	if v, ok := params.(url.Values); ok {
		return v, nil
	}
	rv := reflect.ValueOf(params)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return values, nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil, fmt.Errorf("hsrcpay: query parameters must be a struct, got %s", rv.Kind())
	}
	if err := encodeStruct(rv, values); err != nil {
		return nil, err
	}
	return values, nil
}

func encodeStruct(rv reflect.Value, values url.Values) error {
	rt := rv.Type()
	for i := range rt.NumField() {
		field := rt.Field(i)
		fv := rv.Field(i)
		if field.Anonymous && field.Tag.Get("query") == "" {
			for fv.Kind() == reflect.Pointer {
				if fv.IsNil() {
					break
				}
				fv = fv.Elem()
			}
			if fv.Kind() == reflect.Struct {
				if err := encodeStruct(fv, values); err != nil {
					return err
				}
			}
			continue
		}
		if !field.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("query"), ",")
		if name == "" || name == "-" {
			continue
		}
		text, ok, err := queryValue(fv)
		if err != nil {
			return fmt.Errorf("hsrcpay: query parameter %q: %w", name, err)
		}
		if ok {
			values.Set(name, text)
		}
	}
	return nil
}

func queryValue(fv reflect.Value) (string, bool, error) {
	for fv.Kind() == reflect.Pointer || fv.Kind() == reflect.Interface {
		if fv.IsNil() {
			return "", false, nil
		}
		fv = fv.Elem()
	}
	if fv.Type() == timeType {
		t := fv.Interface().(time.Time)
		if t.IsZero() {
			return "", false, nil
		}
		return t.UTC().Format(time.RFC3339Nano), true, nil
	}
	switch fv.Kind() {
	case reflect.String:
		s := fv.String()
		return s, s != "", nil
	case reflect.Bool:
		if fv.Bool() {
			return "true", true, nil
		}
		return "", false, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(fv.Int(), 10), true, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(fv.Uint(), 10), true, nil
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(fv.Float(), 'f', -1, 64), true, nil
	case reflect.Slice, reflect.Array:
		parts := make([]string, 0, fv.Len())
		for i := range fv.Len() {
			text, ok, err := queryValue(fv.Index(i))
			if err != nil {
				return "", false, err
			}
			if ok {
				parts = append(parts, text)
			}
		}
		if len(parts) == 0 {
			return "", false, nil
		}
		return strings.Join(parts, ","), true, nil
	default:
		return "", false, fmt.Errorf("unsupported kind %s", fv.Kind())
	}
}
