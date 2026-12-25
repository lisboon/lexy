package application_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
)

func TestGetTicketWaits(t *testing.T) {
	tests := map[string]struct {
		act  func(tickets *fakeTickets, watcher *application.TicketWatcher)
		want time.Duration
	}{
		"nothing happens": {func(*fakeTickets, *application.TicketWatcher) {}, 30 * time.Second},
		"service stops":   {func(_ *fakeTickets, watcher *application.TicketWatcher) { watcher.Stop(); watcher.Stop() }, time.Second},
		"ticket settles": {func(tickets *fakeTickets, watcher *application.TicketWatcher) {
			tickets.settled = []matchmaking.TicketID{"1", "gone"}
			_ = watcher.Check(context.Background())
		}, time.Second},
		"check fails": {func(tickets *fakeTickets, watcher *application.TicketWatcher) {
			tickets.settled = []matchmaking.TicketID{"1"}
			tickets.checkErr = errDatabase
			_ = watcher.Check(context.Background())
			tickets.checkErr = nil
		}, 30 * time.Second},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tickets := &fakeTickets{ticket: ticket(t, "1")}
				watcher := application.NewTicketWatcher(tickets, now)
				handler := application.NewGetTicketHandler(tickets, watcher, now)
				waits := make(chan time.Duration, 2)
				started := time.Now()
				for range 2 {
					go func() {
						if _, err := handler.Handle(t.Context(), "1", application.MaxWait); err != nil {
							t.Errorf("Handle: %v", err)
						}
						waits <- time.Since(started)
					}()
				}
				time.Sleep(time.Second)

				test.act(tickets, watcher)

				for range 2 {
					if got := <-waits; got != test.want {
						t.Errorf("waited %v, want %v", got, test.want)
					}
				}
				tickets.asked = nil
				if err := watcher.Check(t.Context()); err != nil || tickets.asked != nil {
					t.Errorf("still follows %v, err = %v", tickets.asked, err)
				}
			})
		})
	}
}

func TestGetTicketReportsWhatEndedTheWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tickets := &fakeTickets{ticket: ticket(t, "1"), settled: []matchmaking.TicketID{"1"}}
		watcher := application.NewTicketWatcher(tickets, now)
		answered := make(chan matchmaking.Status, 1)
		go func() {
			progress, err := application.NewGetTicketHandler(tickets, watcher, now).Handle(t.Context(), "1", application.MaxWait)
			if err != nil {
				t.Errorf("Handle: %v", err)
			}
			answered <- progress.Status
		}()
		synctest.Wait()

		if err := tickets.ticket.Cancel(start); err != nil {
			t.Fatalf("Cancel: %v", err)
		}
		if err := watcher.Check(t.Context()); err != nil {
			t.Fatalf("Check: %v", err)
		}

		if got := <-answered; got != matchmaking.StatusCancelled {
			t.Fatalf("status = %v, want %v", got, matchmaking.StatusCancelled)
		}
	})
}

func TestOneCallerLeavingKeepsTheOthersWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tickets := &fakeTickets{settled: []matchmaking.TicketID{"1"}}
		watcher := application.NewTicketWatcher(tickets, now)
		hasty, leave := context.WithCancel(t.Context())
		go watcher.Wait(hasty, "1")
		settled := false
		go func() {
			watcher.Wait(t.Context(), "1")
			settled = true
		}()
		synctest.Wait()

		leave()
		synctest.Wait()
		if settled {
			t.Fatal("the other caller stopped waiting")
		}
		if err := watcher.Check(t.Context()); err != nil {
			t.Fatalf("Check: %v", err)
		}
		synctest.Wait()

		if !settled {
			t.Fatal("the other caller was forgotten")
		}
	})
}

func TestSettledTicketDoesNotWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cancelled := ticket(t, "1")
		if err := cancelled.Cancel(start); err != nil {
			t.Fatalf("Cancel: %v", err)
		}
		tickets := &fakeTickets{ticket: cancelled}
		started := time.Now()

		progress, err := application.NewGetTicketHandler(tickets, application.NewTicketWatcher(tickets, now), now).Handle(t.Context(), "1", application.MaxWait)

		if waited := time.Since(started); err != nil || progress.Status != matchmaking.StatusCancelled || waited != 0 {
			t.Fatalf("progress = %+v, err = %v, waited %v, want a cancelled ticket at once", progress, err, waited)
		}
	})
}

func TestGetTicketRejectsInvalidWaits(t *testing.T) {
	for _, wait := range []time.Duration{-time.Second, application.MaxWait + time.Second} {
		if _, err := application.NewGetTicketHandler(&fakeTickets{}, nil, now).Handle(t.Context(), "1", wait); !errors.Is(err, application.ErrInvalidWait) {
			t.Errorf("wait of %v = %v, want %v", wait, err, application.ErrInvalidWait)
		}
	}
}
