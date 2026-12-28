package typesense

import (
	"context"
	"strings"

	"github.com/typesense/typesense-go/v3/typesense"
	"github.com/typesense/typesense-go/v3/typesense/api"

	"github.com/WildanFrananda/kinetix-search-service/internal/search"
)

type ProductSearcher struct {
	client   *typesense.Client
	products *Searcher[search.ProductDoc]
}

var _ search.Searcher[search.ProductDoc] = (*ProductSearcher)(nil)

func NewProductSearcher(client *typesense.Client) *ProductSearcher {
	return &ProductSearcher{
		client:   client,
		products: NewSearcher(client, search.Products, DecodeProduct),
	}
}

func (s *ProductSearcher) Search(ctx context.Context, q search.Query) (search.Results[search.ProductDoc], error) {
	results, err := s.products.Search(ctx, q)
	if err != nil {
		return search.Results[search.ProductDoc]{}, err
	}

	s.attachStoreNames(ctx, results.Hits)

	return results, nil
}

func (s *ProductSearcher) Suggest(ctx context.Context, q search.SuggestQuery) ([]string, error) {
	return s.products.Suggest(ctx, q)
}

func (s *ProductSearcher) attachStoreNames(ctx context.Context, hits []search.Hit[search.ProductDoc]) {
	ids := missingMerchantIDs(hits)
	if len(ids) == 0 {
		return
	}

	names := s.lookupStoreNames(ctx, ids)
	if len(names) == 0 {
		return
	}

	for i := range hits {
		if hits[i].Doc.MerchantStoreName != "" || hits[i].Doc.MerchantID.IsZero() {
			continue
		}

		if name, ok := names[hits[i].Doc.MerchantID.String()]; ok {
			hits[i].Doc.MerchantStoreName = name
		}
	}
}

func missingMerchantIDs(hits []search.Hit[search.ProductDoc]) []string {
	seen := make(map[string]struct{}, len(hits))
	ids := make([]string, 0, len(hits))

	for _, hit := range hits {
		if hit.Doc.MerchantStoreName != "" || hit.Doc.MerchantID.IsZero() {
			continue
		}

		id := hit.Doc.MerchantID.String()
		if _, ok := seen[id]; ok {
			continue
		}

		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	return ids
}

func (s *ProductSearcher) lookupStoreNames(ctx context.Context, ids []string) map[string]string {
	quoted := make([]string, 0, len(ids))

	for _, id := range ids {
		q, err := quote(id)
		if err != nil {
			continue
		}

		quoted = append(quoted, q)
	}

	if len(quoted) == 0 {
		return nil
	}

	query := "*"
	queryBy := "display_name"
	filter := "id:=[" + strings.Join(quoted, ",") + "]"
	limit := len(quoted)
	include := "id,display_name"
	params := &api.SearchCollectionParams{
		Q:             &query,
		QueryBy:       &queryBy,
		FilterBy:      &filter,
		Limit:         &limit,
		IncludeFields: &include,
	}

	res, err := s.client.Collection(string(search.Merchants)).Documents().Search(ctx, params)
	if err != nil || res.Hits == nil {
		return nil
	}

	names := make(map[string]string, len(*res.Hits))

	for _, hit := range *res.Hits {
		if hit.Document == nil {
			continue
		}

		id := text(*hit.Document, "id")
		name := strings.TrimSpace(text(*hit.Document, "display_name"))

		if id != "" && name != "" {
			names[id] = name
		}
	}

	return names
}
