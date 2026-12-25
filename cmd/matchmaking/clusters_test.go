package main

import (
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

func writeCluster(t *testing.T, handler http.HandlerFunc, change ...string) (path string) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	folder := t.TempDir()
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	content := fmt.Sprintf(`
clusters:
  - region: sa-east
    server: %q
    namespace: default
    tokenFile: %q
    caFile: %q
`, server.URL, filepath.Join(folder, "token"), filepath.Join(folder, "ca.crt"))
	for name, file := range map[string]string{
		"token": "token", "ca.crt": string(certificate), "clusters.yaml": strings.NewReplacer(change...).Replace(content),
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(file), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	return filepath.Join(folder, "clusters.yaml")
}

func queueWithFleet(t *testing.T, fleet string, regions ...matchmaking.Region) map[matchmaking.QueueName]matchmaking.Queue {
	t.Helper()
	size := matchmaking.Range{Min: 1, Max: 1}
	rules := matchmaking.Rules{Name: "duel", Teams: size, TeamSize: size, TicketLifetime: time.Minute, Fleet: fleet}
	if fleet != "" {
		rules.MaxDuration = time.Hour
	}
	if len(regions) > 0 {
		rules.Regions = matchmaking.Regions{Names: regions, Ideal: 80, Limit: 160}
	}
	queue, err := matchmaking.NewQueue(rules)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return map[matchmaking.QueueName]matchmaking.Queue{"duel": queue}
}

func TestEveryRegionWithAFleetNeedsACluster(t *testing.T) {
	path := writeCluster(t, http.NotFound)
	tests := map[string]struct {
		path   string
		queues map[matchmaking.QueueName]matchmaking.Queue
		want   error
	}{
		"complete":                 {path, queueWithFleet(t, "duos", "sa-east"), nil},
		"one region is missing":    {path, queueWithFleet(t, "duos", "sa-east", "us-east"), errMissingCluster},
		"queue without regions":    {path, queueWithFleet(t, "duos"), errMissingCluster},
		"no file":                  {"", queueWithFleet(t, "duos", "sa-east"), errMissingCluster},
		"no fleet and no file":     {"", queueWithFleet(t, "", "sa-east"), nil},
		"cluster without a region": {writeCluster(t, http.NotFound, "- region: sa-east\n    server", "- server"), queueWithFleet(t, "duos"), nil},
		"file that does not exist": {"missing.yaml", nil, os.ErrNotExist},
		"cluster without a token":  {writeCluster(t, http.NotFound, "    tokenFile", "    # tokenFile"), nil, errIncompleteCluster},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := readClusters(test.path, test.queues); !errors.Is(err, test.want) {
				t.Fatalf("err = %v, want %v", err, test.want)
			}
		})
	}
}

func TestTwoClustersInARegionAreRefused(t *testing.T) {
	folder := filepath.ToSlash(filepath.Dir(writeCluster(t, http.NotFound)))
	cluster := fmt.Sprintf("  - {region: sa-east, server: a, namespace: a, tokenFile: a, caFile: %s/ca.crt}\n", folder)
	path := filepath.Join(t.TempDir(), "clusters.yaml")
	if err := os.WriteFile(path, []byte("clusters:\n"+cluster+cluster), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if _, err := readClusters(path, nil); !errors.Is(err, errRepeatedCluster) {
		t.Fatalf("err = %v, want %v", err, errRepeatedCluster)
	}
}

func TestMistakesInTheClusterFileAreReported(t *testing.T) {
	_, err := readClusters(writeCluster(t, http.NotFound, "namespace", "namespase"), nil)

	if err == nil || !strings.Contains(err.Error(), "namespase") {
		t.Fatalf("err = %v, want it to mention namespase", err)
	}
}
