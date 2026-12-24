package main

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/lisboon/lexy/internal/matchmaking"
)

const examples = "../../examples/matchmaking/"

func TestExampleQueuesAreRead(t *testing.T) {
	queues, err := readQueues([]string{examples + "duel.yaml", " " + examples + "ranked.yaml", examples + "raid.yaml"})
	if err != nil {
		t.Fatalf("readQueues: %v", err)
	}

	for _, name := range []matchmaking.QueueName{"duel", "ranked", "raid"} {
		if _, found := queues[name]; !found {
			t.Errorf("queue %s is missing", name)
		}
	}
}

func TestInvalidQueueFilesAreRefused(t *testing.T) {
	if _, err := readQueues([]string{""}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no file = %v, want %v", err, fs.ErrNotExist)
	}
	if _, err := readQueues([]string{examples + "duel.yaml", examples + "duel.yaml"}); !errors.Is(err, errRepeatedQueue) {
		t.Errorf("repeated queue = %v, want %v", err, errRepeatedQueue)
	}
	if _, err := readQueues([]string{examples + "players.yaml"}); err == nil {
		t.Error("a file that is not a queue was accepted")
	}
}
