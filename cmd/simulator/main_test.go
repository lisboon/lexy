package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	duel = `
queue: duel
teams: 2
teamSize: 1
patience: 30s
ticketLifetime: 5m
goals:
  - {signal: skill, measure: spread, ideal: 100}
  - {signal: skill, measure: balance, ideal: 50, limit: 200}
`
	solos = `
groupsPerMinute: 10
groupSizes: {1: 1}
signals:
  skill: {normal: {average: 1500, deviation: 100}}
  playstyle: {uniform: {min: 0, max: 1}}
  healer: {weights: {0: 4, 1: 1}}
`
	twoRegions = `
regions: {names: [sa-east, us-east, mars], ideal: 80, limit: 160}
`
	twoCountries = `
locations:
  brazil: {weight: 1, latencies: {sa-east: 20, us-east: 130}}
  canada: {weight: 1, latencies: {sa-east: 150, us-east: 40}}
`
)

var betweenCells = regexp.MustCompile(` {2,}`)

func runWith(t *testing.T, queue, players string, timeout time.Duration) (string, error) {
	t.Helper()
	folder := t.TempDir()
	paths := []string{filepath.Join(folder, "queue.yaml"), filepath.Join(folder, "players.yaml")}
	for i, content := range []string{queue, players} {
		if err := os.WriteFile(paths[i], []byte(content), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	var output strings.Builder
	err := run(paths, timeout, &output)
	return output.String(), err
}

func rowsOf(output string) map[string][]string {
	rows := make(map[string][]string)
	for line := range strings.Lines(output) {
		cells := betweenCells.Split(strings.TrimSpace(line), -1)
		rows[cells[0]] = cells[1:]
	}
	return rows
}

func TestSimulatorComparesTheQueueWithItsVariations(t *testing.T) {
	output, err := runWith(t, duel, solos, time.Minute)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	rows := rowsOf(output)
	for name, cells := range map[string]int{
		"skill spread":          1,
		"skill balance":         1,
		"1":                     4,
		"Any":                   4,
		"As configured":         5,
		"Patience of 15s":       5,
		"Patience of 1m0s":      5,
		"Without skill spread":  5,
		"Without skill balance": 5,
	} {
		if got := len(rows[name]); got != cells {
			t.Errorf("%q has %d cells, want %d in:\n%s", name, got, cells, output)
		}
	}
}

func TestSimulatorShowsTheLatencyOfEachRegion(t *testing.T) {
	output, err := runWith(t, duel+twoRegions, solos+twoCountries, time.Minute)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	rows := rowsOf(output)
	if near, far := rows["Only the nearest region"], rows["As configured"]; near[4] != "40 ms" || far[4] != "130 ms" {
		t.Fatalf("95%% latency = %s in the nearest region and %s as configured, want 40 ms and 130 ms:\n%s", near[4], far[4], output)
	}
	if got := rows["sa-east"]; len(got) != 5 || got[1] != "20 ms" || got[2] != "150 ms" || got[4] != "130 ms" {
		t.Fatalf("sa-east = %v, want brazilians and some canadians", got)
	}
	if got := strings.Join(rows["mars"], " "); got != "0 - - - -" {
		t.Fatalf("mars = %q, want no matches", got)
	}
}

func TestSimulatorPointsAtAnImpossibleGoal(t *testing.T) {
	impossible := strings.Replace(duel, "ideal: 100}", "ideal: 0.000001, limit: 0.000001}", 1)

	output, err := runWith(t, impossible, solos, time.Minute)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	rows := rowsOf(output)
	for _, name := range []string{"As configured", "Without skill balance"} {
		if got := strings.Join(rows[name], " "); got != "- - - 100.0% -" {
			t.Fatalf("%s = %q, want nobody matched", name, got)
		}
	}
	if got := rows["Without skill spread"]; len(got) != 5 || got[3] != "0.0%" {
		t.Fatalf("without the goal = %v, want everybody matched", got)
	}
}

func TestSimulatorStopsInTime(t *testing.T) {
	output, err := runWith(t, duel, solos, 0)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if got := rowsOf(output)["As configured"]; len(got) != 1 || got[0] != "not finished in time" {
		t.Fatalf("as configured = %v, want not finished in time", got)
	}
}

func TestSimulatorSkipsAPatienceThatTheQueueCannotHave(t *testing.T) {
	impatient := strings.Replace(duel, "patience: 30s", "patience: 0s", 1)
	patient := strings.Replace(duel, "patience: 30s", "patience: 4m", 1)
	for _, queue := range []string{impatient, patient} {
		output, err := runWith(t, queue, solos, 0)
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		if strings.Contains(output, "Patience of 0s") || strings.Contains(output, "Patience of 8m0s") {
			t.Fatalf("output has a patience that the queue cannot have:\n%s", output)
		}
	}
}

func TestSimulatorExplainsMistakes(t *testing.T) {
	tests := []struct {
		name    string
		queue   string
		players string
		want    string
	}{
		{"queue", strings.Replace(duel, "teams", "team", 1), solos, "parse the queue"},
		{"players", duel, strings.Replace(solos, "groupSizes", "sizes", 1), "parse the players"},
		{"groups per minute", duel, strings.Replace(solos, "10", "ten", 1), "parse the players"},
		{"arrivals", duel, strings.Replace(solos, "10", "{quietest: 5, busiest: 1}", 1), "groups per minute"},
		{"signal with two shapes", duel, strings.Replace(solos, "deviation: 100}", "deviation: 100}, weights: {1: 1}", 1), "signal skill must have one of"},
		{"signal without a shape", duel, strings.Replace(solos, "{normal: {average: 1500, deviation: 100}}", "{}", 1), "signal skill must have one of"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runWith(t, tt.queue, tt.players, time.Minute)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestSimulatorNeedsTwoFiles(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	example := filepath.Join("..", "..", "examples", "matchmaking", "ranked.yaml")
	for _, paths := range [][]string{nil, {example}, {missing, example}, {example, missing}} {
		if err := run(paths, time.Minute, &strings.Builder{}); err == nil {
			t.Fatalf("run(%v) = nil, want an error", paths)
		}
	}
}

func TestExamplesCanBeSimulated(t *testing.T) {
	folder := filepath.Join("..", "..", "examples", "matchmaking")
	for _, queue := range []string{"ranked.yaml", "raid.yaml"} {
		paths := []string{filepath.Join(folder, queue), filepath.Join(folder, "players.yaml")}
		if err := run(paths, 0, &strings.Builder{}); err != nil {
			t.Fatalf("%s: %v", queue, err)
		}
	}
}
