package main

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/simulation"
)

var errInvalidDistribution = errors.New("must have one of normal, uniform or weights")

type playersFile struct {
	GroupsPerMinute arrivalsField                      `yaml:"groupsPerMinute"`
	GroupSizes      simulation.Weights[int]            `yaml:"groupSizes"`
	Signals         map[matchmaking.Signal]signalField `yaml:"signals"`
	Locations       map[string]simulation.Location     `yaml:"locations"`
}

type arrivalsField simulation.Arrivals

type signalField struct {
	Normal  *simulation.Normal          `yaml:"normal"`
	Uniform *simulation.Uniform         `yaml:"uniform"`
	Weights simulation.Weights[float64] `yaml:"weights"`
}

func parsePlayers(data []byte) (simulation.Players, error) {
	var file playersFile
	if err := yaml.Load(data, &file, yaml.WithKnownFields()); err != nil {
		return simulation.Players{}, fmt.Errorf("parse the players: %w", err)
	}
	players := simulation.Players{
		Arrivals:   simulation.Arrivals(file.GroupsPerMinute),
		GroupSizes: file.GroupSizes,
		Signals:    make(map[matchmaking.Signal]simulation.Distribution, len(file.Signals)),
		Locations:  file.Locations,
	}
	for signal, field := range file.Signals {
		distribution, err := field.distribution()
		if err != nil {
			return simulation.Players{}, fmt.Errorf("parse the players: signal %s %w", signal, err)
		}
		players.Signals[signal] = distribution
	}
	return players, nil
}

func (f *arrivalsField) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return node.Decode((*simulation.Arrivals)(f))
	}
	var groups float64
	if err := node.Decode(&groups); err != nil {
		return err
	}
	*f = arrivalsField{Quietest: groups, Busiest: groups}
	return nil
}

func (f signalField) distribution() (simulation.Distribution, error) {
	var distributions []simulation.Distribution
	if f.Normal != nil {
		distributions = append(distributions, *f.Normal)
	}
	if f.Uniform != nil {
		distributions = append(distributions, *f.Uniform)
	}
	if f.Weights != nil {
		distributions = append(distributions, f.Weights)
	}
	if len(distributions) != 1 {
		return nil, errInvalidDistribution
	}
	return distributions[0], nil
}
