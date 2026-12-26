package config_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/config"
)

const ranked = `
queue: ranked
teams: {min: 2, max: 4}
teamSize: 5
patience: 90s
ticketLifetime: 10m
goals:
  - signal: skill
    measure: spread
    ideal: 400
  - signal: skill
    measure: balance
    ideal: 35
    limit: 70
    groupBonus: {2: 25}
regions: {names: [sa-east, us-east], ideal: 80, limit: 160}
fleet: ranked-servers
maxDuration: 1h
`

func TestParseRules(t *testing.T) {
	want := matchmaking.Rules{
		Name:           "ranked",
		Teams:          matchmaking.Range{Min: 2, Max: 4},
		TeamSize:       matchmaking.Range{Min: 5, Max: 5},
		Patience:       90 * time.Second,
		TicketLifetime: 10 * time.Minute,
		Goals: []matchmaking.Goal{
			{Signal: "skill", Measure: matchmaking.MeasureSpread, Ideal: 400, Limit: matchmaking.NoLimit},
			{Signal: "skill", Measure: matchmaking.MeasureBalance, Ideal: 35, Limit: 70, GroupBonus: map[int]float64{2: 25}},
		},
		Regions:     matchmaking.Regions{Names: []matchmaking.Region{"sa-east", "us-east"}, Ideal: 80, Limit: 160},
		Fleet:       "ranked-servers",
		MaxDuration: time.Hour,
	}

	got, err := config.ParseRules([]byte(ranked))
	if err != nil {
		t.Fatalf("ParseRules: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rules = %+v, want %+v", got, want)
	}
}

func TestParseRulesRejectsMistakes(t *testing.T) {
	tests := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{"unknown field", "patience", "patiense", "patiense"},
		{"unknown field in a goal", "limit", "limits", "limits"},
		{"duration without a unit", "90s", "90", "time.Duration"},
		{"team size that is not a number", "teamSize: 5", "teamSize: five", "five"},
		{"unknown field in the regions", "names", "name", "name"},
		{"unknown measure", "balance", "average", "goal 2 must have spread or balance"},
		{"goal without a measure", "    measure: spread\n", "", "goal 1 must have spread or balance"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.ParseRules([]byte(strings.Replace(ranked, tt.old, tt.new, 1)))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestParseRulesAppliesTheRulesOfTheQueue(t *testing.T) {
	_, err := config.ParseRules([]byte(strings.Replace(ranked, "min: 2", "mim: 2", 1)))

	if !errors.Is(err, matchmaking.ErrInvalidTeams) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrInvalidTeams)
	}
}
