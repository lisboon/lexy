package config

import (
	"errors"
	"fmt"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/lisboon/lexy/internal/matchmaking"
)

var errUnknownMeasure = errors.New("must have spread or balance as its measure")

type queueFile struct {
	Queue          string        `yaml:"queue"`
	Teams          rangeField    `yaml:"teams"`
	TeamSize       rangeField    `yaml:"teamSize"`
	Patience       time.Duration `yaml:"patience"`
	TicketLifetime time.Duration `yaml:"ticketLifetime"`
	Goals          []goalField   `yaml:"goals"`
	Regions        regionsField  `yaml:"regions"`
	Fleet          string        `yaml:"fleet"`
	MaxDuration    time.Duration `yaml:"maxDuration"`
}

type regionsField struct {
	Names []matchmaking.Region `yaml:"names"`
	Ideal int                  `yaml:"ideal"`
	Limit int                  `yaml:"limit"`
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

func ParseRules(data []byte) (matchmaking.Rules, error) {
	var file queueFile
	if err := yaml.Load(data, &file, yaml.WithKnownFields()); err != nil {
		return matchmaking.Rules{}, fmt.Errorf("parse the queue: %w", err)
	}
	rules := matchmaking.Rules{
		Name:           matchmaking.QueueName(file.Queue),
		Teams:          matchmaking.Range(file.Teams),
		TeamSize:       matchmaking.Range(file.TeamSize),
		Patience:       file.Patience,
		TicketLifetime: file.TicketLifetime,
		Regions:        matchmaking.Regions(file.Regions),
		Fleet:          file.Fleet,
		MaxDuration:    file.MaxDuration,
	}
	for i, field := range file.Goals {
		goal, err := field.goal()
		if err != nil {
			return matchmaking.Rules{}, fmt.Errorf("parse the queue: goal %d %w", i+1, err)
		}
		rules.Goals = append(rules.Goals, goal)
	}
	if _, err := matchmaking.NewQueue(rules); err != nil {
		return matchmaking.Rules{}, err
	}
	return rules, nil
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
