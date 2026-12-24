package config

import (
	"errors"
	"fmt"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/lisboon/lexy/internal/matchmaking"
)

var errUnknownMeasure = errors.New("must have spread or balance as its measure")

type Queue struct {
	Name           matchmaking.QueueName
	Teams          matchmaking.Range
	TeamSize       matchmaking.Range
	Patience       time.Duration
	TicketLifetime time.Duration
	Goals          []matchmaking.Goal
}

type queueFile struct {
	Queue          string        `yaml:"queue"`
	Teams          rangeField    `yaml:"teams"`
	TeamSize       rangeField    `yaml:"teamSize"`
	Patience       time.Duration `yaml:"patience"`
	TicketLifetime time.Duration `yaml:"ticketLifetime"`
	Goals          []goalField   `yaml:"goals"`
}

type goalField struct {
	Signal     string          `yaml:"signal"`
	Measure    string          `yaml:"measure"`
	Ideal      float64         `yaml:"ideal"`
	Limit      *float64        `yaml:"limit"`
	GroupBonus map[int]float64 `yaml:"groupBonus"`
}

type rangeField matchmaking.Range

var measures = map[string]matchmaking.Measure{
	"spread":  matchmaking.MeasureSpread,
	"balance": matchmaking.MeasureBalance,
}

func ParseQueue(data []byte) (Queue, error) {
	var file queueFile
	if err := yaml.Load(data, &file, yaml.WithKnownFields()); err != nil {
		return Queue{}, fmt.Errorf("parse the queue: %w", err)
	}
	queue := Queue{
		Name:           matchmaking.QueueName(file.Queue),
		Teams:          matchmaking.Range(file.Teams),
		TeamSize:       matchmaking.Range(file.TeamSize),
		Patience:       file.Patience,
		TicketLifetime: file.TicketLifetime,
	}
	for i, field := range file.Goals {
		goal, err := field.goal()
		if err != nil {
			return Queue{}, fmt.Errorf("parse the queue: goal %d %w", i+1, err)
		}
		queue.Goals = append(queue.Goals, goal)
	}
	if _, err := queue.Build(); err != nil {
		return Queue{}, err
	}
	return queue, nil
}

func (q Queue) Build() (matchmaking.Queue, error) {
	return matchmaking.NewQueue(q.Name, q.Teams, q.TeamSize, q.Patience, q.TicketLifetime, q.Goals...)
}

func (f goalField) goal() (matchmaking.Goal, error) {
	measure, known := measures[f.Measure]
	if !known {
		return matchmaking.Goal{}, errUnknownMeasure
	}
	goal := matchmaking.Goal{
		Signal:     matchmaking.Signal(f.Signal),
		Measure:    measure,
		Ideal:      f.Ideal,
		Limit:      matchmaking.NoLimit,
		GroupBonus: f.GroupBonus,
	}
	if f.Limit != nil {
		goal.Limit = *f.Limit
	}
	return goal, nil
}

func (f *rangeField) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		var size int
		if err := node.Decode(&size); err != nil {
			return err
		}
		*f = rangeField{Min: size, Max: size}
		return nil
	}
	return node.Decode((*matchmaking.Range)(f))
}
