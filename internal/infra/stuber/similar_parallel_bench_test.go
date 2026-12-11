package stuber_test

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/bavix/gripmock/v3/internal/infra/stuber"
)

func BenchmarkFindByQueryMixed500kParallel(b *testing.B) {
	searcher := newMixedBenchmarkSearcher(500_000)
	orderQuery, productQuery := mixed500kQueries()

	for _, query := range []stuber.Query{orderQuery, productQuery} {
		result, err := searcher.FindByQuery(query)
		require.NoError(b, err)
		require.NotNil(b, result)
		require.NotNil(b, result.Found())
	}

	b.ReportAllocs()
	b.SetParallelism(max(1, 100/runtime.GOMAXPROCS(0)))
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		iteration := 0

		for pb.Next() {
			if iteration&1 == 0 {
				_, _ = searcher.FindByQuery(orderQuery)
			} else {
				_, _ = searcher.FindByQuery(productQuery)
			}

			iteration++
		}
	})
}

func newMixedBenchmarkSearcher(stubCount int) *stuber.Budgerigar {
	orderCount := stubCount / 2
	stubs := make([]*stuber.Stub, stubCount)

	for i := range orderCount {
		stubs[i] = &stuber.Stub{
			ID:      uuid.New(),
			Service: "EcommerceService",
			Method:  "CreateOrder",
			Input: stuber.InputData{Equals: map[string]any{
				"user_id":        fmt.Sprintf("user-%06d", i%(orderCount/4)),
				"payment_method": []string{"card", "wallet", "bank_transfer"}[i%3],
				"items": []any{map[string]any{
					"product_id": fmt.Sprintf("product-%06d", i),
					"quantity":   2,
				}},
			}},
		}
	}

	for i := range orderCount {
		stubs[orderCount+i] = &stuber.Stub{
			ID:      uuid.New(),
			Service: "EcommerceService",
			Method:  "GetProduct",
			Input: stuber.InputData{Equals: map[string]any{
				"product_id": fmt.Sprintf("product-%06d", i),
				"user_id":    fmt.Sprintf("user-%06d", i%(orderCount/4)),
			}},
		}
	}

	searcher := stuber.NewBudgerigar()
	searcher.PutMany(stubs...)

	return searcher
}

func TestMixedBenchmarkFixture(t *testing.T) {
	t.Parallel()

	const count = 16

	searcher := newMixedBenchmarkSearcher(count)
	require.Len(t, searcher.All(), count)

	orderQuery, productQuery := mixed500kQueries()

	for _, query := range []stuber.Query{orderQuery, productQuery} {
		stubs, err := searcher.FindBy(query.Service, query.Method)
		require.NoError(t, err)
		require.Len(t, stubs, count/2)

		result, err := searcher.FindByQuery(query)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.NotNil(t, result.Found())
		require.Equal(t, query.Input[0], result.Found().Input.Equals)
	}
}

func mixed500kQueries() (stuber.Query, stuber.Query) {
	orderQuery := stuber.Query{
		Service: "EcommerceService",
		Method:  "CreateOrder",
		Input: []map[string]any{{
			"user_id":        "user-000000",
			"payment_method": "card",
			"items": []any{map[string]any{
				"product_id": "product-000000",
				"quantity":   2,
			}},
		}},
	}
	productQuery := stuber.Query{
		Service: "EcommerceService",
		Method:  "GetProduct",
		Input: []map[string]any{{
			"product_id": "product-000000",
			"user_id":    "user-000000",
		}},
	}

	return orderQuery, productQuery
}
