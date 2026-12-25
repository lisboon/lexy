package application

import (
	"cmp"
	"sync"
)

func forEach[T any](items []T, task func(T) error) error {
	failures := make([]error, len(items))
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Go(func() { failures[i] = task(item) })
	}
	wg.Wait()
	return cmp.Or(failures...)
}
