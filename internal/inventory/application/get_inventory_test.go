package application_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/application"
)

type memoryReader struct {
	stacks []inventory.Stack
	err    error
}

func (r memoryReader) ListStacks(_ context.Context, _ inventory.PlayerID, after inventory.ItemID, limit int32) ([]inventory.Stack, error) {
	var page []inventory.Stack
	for _, stack := range r.stacks {
		if stack.ItemID > after && len(page) < int(limit) {
			page = append(page, stack)
		}
	}
	return page, r.err
}

func readerWith(items int) memoryReader {
	stacks := make([]inventory.Stack, items)
	for i := range stacks {
		stacks[i] = inventory.Stack{ItemID: inventory.ItemID(fmt.Sprintf("item-%04d", i)), Quantity: 1}
	}
	return memoryReader{stacks: stacks}
}

func TestGetInventoryLimitsThePage(t *testing.T) {
	tests := []struct {
		name      string
		items     int
		pageSize  int32
		want      int
		wantToken string
	}{
		{"no items", 0, 0, 0, ""},
		{"default size", 1001, 0, 1000, "item-0999"},
		{"size above the limit", 1001, 5000, 1000, "item-0999"},
		{"more items than the page", 3, 2, 2, "item-0001"},
		{"exactly one page", 2, 2, 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := application.NewGetInventoryHandler(readerWith(tt.items))

			page, err := handler.Handle(t.Context(), application.InventoryRequest{PlayerID: "a", PageSize: tt.pageSize})
			if err != nil {
				t.Fatalf("Handle: %v", err)
			}

			if len(page.Stacks) != tt.want || page.NextPageToken != tt.wantToken {
				t.Fatalf("got %d stacks and token %q, want %d and %q", len(page.Stacks), page.NextPageToken, tt.want, tt.wantToken)
			}
		})
	}
}

func TestGetInventoryRejectsInvalidRequest(t *testing.T) {
	tests := []struct {
		name    string
		request application.InventoryRequest
		want    error
	}{
		{"empty player id", application.InventoryRequest{}, inventory.ErrInvalidPlayerID},
		{"null byte in page token", application.InventoryRequest{PlayerID: "a", PageToken: "a\x00b"}, application.ErrInvalidPageToken},
		{"negative page size", application.InventoryRequest{PlayerID: "a", PageSize: -1}, application.ErrInvalidPageSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := application.NewGetInventoryHandler(readerWith(1)).Handle(t.Context(), tt.request)

			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestGetInventoryReturnsReaderFailure(t *testing.T) {
	failure := errors.New("database unavailable")

	_, err := application.NewGetInventoryHandler(memoryReader{err: failure}).Handle(t.Context(), application.InventoryRequest{PlayerID: "a"})

	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want %v", err, failure)
	}
}
