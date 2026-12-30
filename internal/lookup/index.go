// Package lookup provides typed indexes for the source-specific lookup packages.
package lookup

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

type rows[T any] struct {
	records []*T
	err     error
}

// Rows adapts the public func(context.Context) callbacks without sharing
// initialization state between constructors.
func Rows[T any](records []*T, err error) func(context.Context) {
	return func(ctx context.Context) {
		dest, ok := ctx.Value(key[T]{}).(*rows[T])
		if ok {
			dest.records = records
			dest.err = err
		}
	}
}

type key[T any] struct{}

// Index keeps additions separate from its immutable initial records.
type Index[T any] struct {
	base  map[string][]*T
	mu    sync.Mutex
	added map[string][]*T
}

// Build creates an independent index for one data source.
func (idx *Index[T]) Build(ctx context.Context, load func(context.Context), codes func(*T) []string) error {

	if load == nil {
		return fmt.Errorf("Missing lookup initializer")
	}

	result := &rows[T]{err: fmt.Errorf("Lookup initializer did not supply records")}
	load(context.WithValue(ctx, key[T]{}, result))

	if result.err != nil {
		return result.err
	}

	base := make(map[string][]*T)

	for _, record := range result.records {

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if record == nil {
			return fmt.Errorf("Missing lookup record")
		}

		add(base, record, codes(record))
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	idx.base = base
	return nil
}

// Cache shares only successful embedded builds.
type Cache[T any] struct {
	mu   sync.Mutex
	base map[string][]*T
}

// Load initializes idx from cached records or retries a previously failed build.
func (c *Cache[T]) Load(ctx context.Context, idx *Index[T], build func() error) error {

	c.mu.Lock()
	defer c.mu.Unlock()

	if ctx.Err() != nil {
		return ctx.Err()
	}

	if c.base == nil {
		err := build()

		if err != nil {
			return err
		}

		c.base = idx.base
	}

	idx.base = c.base
	return nil
}

func add[T any](table map[string][]*T, record *T, codes []string) {

	for i, code := range codes {
		if code != "" && !slices.Contains(codes[:i], code) {
			table[code] = append(table[code], record)
		}
	}
}

// Append indexes one record under its distinct aliases.
func (idx *Index[T]) Append(record *T, codes []string) {

	idx.mu.Lock()
	defer idx.mu.Unlock()

	if idx.added == nil {
		idx.added = make(map[string][]*T)
	}

	add(idx.added, record, codes)
}

// Find returns an independent slice so callers can sort matches in place.
func (idx *Index[T]) Find(code string) []*T {

	idx.mu.Lock()
	defer idx.mu.Unlock()

	return append(slices.Clone(idx.base[code]), idx.added[code]...)
}
