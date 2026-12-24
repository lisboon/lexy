package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking/config"
)

var errUsage = errors.New("usage: simulator [-timeout 1m] queue.yaml players.yaml")

func main() {
	timeout := flag.Duration("timeout", time.Minute, "how long the simulation can take")
	flag.Parse()
	if err := run(flag.Args(), *timeout, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(paths []string, timeout time.Duration, output io.Writer) error {
	if len(paths) != 2 {
		return errUsage
	}
	queueData, err := os.ReadFile(paths[0])
	if err != nil {
		return err
	}
	rules, err := config.ParseRules(queueData)
	if err != nil {
		return err
	}
	playersData, err := os.ReadFile(paths[1])
	if err != nil {
		return err
	}
	players, err := parsePlayers(playersData)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	all := scenarios(rules)
	if err := simulate(ctx, all, rules.Goals, players); err != nil {
		return err
	}
	return writeReport(output, rules, all)
}
