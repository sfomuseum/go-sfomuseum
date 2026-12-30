// Package parallel collects independent results in input order.
package parallel

import (
	"context"
	"errors"
)

// Map runs fn once per input. Each worker can finish even after cancellation.
func Map[T, R any](ctx context.Context, inputs []T, fn func(T) (R, error)) ([]R, error) {

	type result struct {
		index int
		value R
		err   error
	}

	ch := make(chan result, len(inputs))

	for i, input := range inputs {

		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		go func() {
			value, err := fn(input)
			ch <- result{i, value, err}
		}()
	}

	values := make([]R, len(inputs))
	errs := make([]error, 0)

	for range inputs {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case r := <-ch:
			if r.err != nil {
				errs = append(errs, r.err)
			}
			values[r.index] = r.value
		}
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	return values, errors.Join(errs...)
}
