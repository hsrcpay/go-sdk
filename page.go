package hsrcpay

import (
	"context"
	"iter"
)

// Page is one page of a paginated list.
type Page[T any] struct {
	Data  []T `json:"data"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Pages int `json:"pages"`
}

// HasMore reports whether a later page exists.
func (p *Page[T]) HasMore() bool { return p != nil && p.Page < p.Pages }

// PageParams selects a page of a list. Both fields are optional; the API defaults apply.
type PageParams struct {
	// Page is 1-based.
	Page *int `json:"-" query:"page"`
	// Limit is the page size.
	Limit *int `json:"-" query:"limit"`
}

func (p *PageParams) validatePage(v *validation) {
	if p == nil {
		return
	}
	if p.Page != nil && *p.Page <= 0 {
		v.add("page", "must be positive")
	}
	if p.Limit != nil && *p.Limit <= 0 {
		v.add("limit", "must be positive")
	}
}

// pager is implemented by list params that embed PageParams.
type pager interface {
	pageParams() *PageParams
}

func (p *PageParams) pageParams() *PageParams { return p }

// paginate walks every page from the one params selects, yielding each item. It stops at the first error, which is
// yielded once with a zero item. fetch is called with the 1-based page number.
func paginate[T any](ctx context.Context, start *PageParams, fetch func(ctx context.Context, page int) (*Page[T], error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		page := 1
		if start != nil && start.Page != nil {
			page = *start.Page
		}
		for {
			result, err := fetch(ctx, page)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, item := range result.Data {
				if !yield(item, nil) {
					return
				}
			}
			if !result.HasMore() || len(result.Data) == 0 {
				return
			}
			page = result.Page + 1
		}
	}
}

// withPage returns a copy of params with Page set. params is a pointer to a struct that embeds PageParams.
func withPage[P any, PP interface {
	*P
	pager
}](params PP, page int) PP {
	clone := new(P)
	if params != nil {
		*clone = *params
	}
	PP(clone).pageParams().Page = &page
	return clone
}
