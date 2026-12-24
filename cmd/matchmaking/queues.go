package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/config"
)

var errRepeatedQueue = errors.New("two files have a queue with the same name")

func readQueues(paths []string) (map[matchmaking.QueueName]matchmaking.Queue, error) {
	queues := make(map[matchmaking.QueueName]matchmaking.Queue, len(paths))
	for _, path := range paths {
		queue, err := readQueue(strings.TrimSpace(path))
		if err != nil {
			return nil, err
		}
		if _, repeated := queues[queue.Name()]; repeated {
			return nil, fmt.Errorf("%w: %s", errRepeatedQueue, queue.Name())
		}
		queues[queue.Name()] = queue
	}
	return queues, nil
}

func readQueue(path string) (matchmaking.Queue, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return matchmaking.Queue{}, err
	}
	rules, err := config.ParseRules(data)
	if err != nil {
		return matchmaking.Queue{}, fmt.Errorf("%s: %w", path, err)
	}
	return matchmaking.NewQueue(rules)
}
