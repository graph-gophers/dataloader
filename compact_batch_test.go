package dataloader

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

func ExampleWrapCompactBatch() {
	prices := map[string]int{"apple": 5, "sample": 0}
	batch := WrapCompactBatch(func(_ context.Context, keys []string) []Result[int] {
		results := make([]Result[int], len(keys))
		for i, key := range keys {
			price, ok := prices[key]
			if !ok {
				results[i].Error = ErrNoResultProvided
				continue
			}
			results[i].Data = price
		}
		return results
	})
	loader := NewBatchedLoader(batch)
	pricesForKeys, errs := loader.LoadMany(context.Background(), []string{"apple", "sample", "pear"})()
	fmt.Println(pricesForKeys)
	fmt.Println(errs)
	// Output:
	// [5 0 0]
	// [<nil> <nil> no result provided]
}

func TestWrapCompactBatch(t *testing.T) {
	ctx := t.Context()
	keys := []string{"first", "missing", "zero"}
	missing := errors.New("missing")
	results := []Result[int]{{Data: 42}, {Error: missing}, {}}
	batch := WrapCompactBatch(func(gotCtx context.Context, gotKeys []string) []Result[int] {
		if gotCtx != ctx || !slices.Equal(gotKeys, keys) {
			t.Fatal("batch did not receive the original context and keys")
		}
		return results
	})

	got := batch(ctx, keys)
	if len(got) != len(results) {
		t.Fatalf("got %d results, want %d", len(got), len(results))
	}
	for i := range results {
		if got[i] != &results[i] {
			t.Errorf("result %d does not point into the returned slice", i)
		}
	}
}

func TestWrapCompactBatchNil(t *testing.T) {
	batch := WrapCompactBatch(func(context.Context, []string) []Result[int] {
		return nil
	})
	if got := batch(t.Context(), nil); got != nil {
		t.Fatalf("got %v for a nil result slice, want nil", got)
	}
}

func TestWrapCompactBatchLengthMismatch(t *testing.T) {
	batch := WrapCompactBatch(func(context.Context, []int) []Result[int] {
		return []Result[int]{{Data: 1}}
	})
	loader := NewBatchedLoader(batch, WithWait[int, int](time.Hour))
	first := loader.Load(t.Context(), 1)
	second := loader.Load(t.Context(), 2)
	loader.Flush()
	for _, thunk := range []Thunk[int]{first, second} {
		if _, err := thunk(); err == nil {
			t.Error("expected the loader to reject a short result slice")
		}
	}
}

func BenchmarkBatchResults(b *testing.B) {
	keys := make([]int, 10_000)
	for i := range keys {
		keys[i] = i
	}
	bench := func(b *testing.B, batch BatchFunc[int, int]) {
		b.ReportAllocs()
		for b.Loop() {
			batch(b.Context(), keys)
		}
	}
	b.Run("Individual", func(b *testing.B) {
		bench(b, func(_ context.Context, keys []int) []*Result[int] {
			results := make([]*Result[int], len(keys))
			for i, k := range keys {
				results[i] = &Result[int]{Data: k}
			}
			return results
		})
	})
	b.Run("Compact", func(b *testing.B) {
		bench(b, WrapCompactBatch(func(_ context.Context, keys []int) []Result[int] {
			results := make([]Result[int], len(keys))
			for i, k := range keys {
				results[i].Data = k
			}
			return results
		}))
	})
}
