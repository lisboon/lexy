package agones_test

import (
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lisboon/lexy/internal/session"
	"github.com/lisboon/lexy/internal/session/agones"
)

const (
	allocations = "POST /apis/allocation.agones.dev/v1/namespaces/games/gameserverallocations"
	gameServer  = "DELETE /apis/agones.dev/v1/namespaces/games/gameservers/duos-1"
	allocated   = `{"status":{"state":"Allocated","gameServerName":"duos-1","address":"10.0.0.1","ports":[{"name":"game","port":7152},{"name":"query","port":7153}]}}`
	unallocated = `{"status":{"state":"UnAllocated"}}`
)

type answer struct {
	status int
	body   string
}

type cluster struct {
	client    *agones.Client
	tokenFile string
	requests  []string
	tokens    []string
}

func newCluster(t *testing.T, answers map[string]answer) *cluster {
	t.Helper()
	fake := &cluster{tokenFile: filepath.Join(t.TempDir(), "token")}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := r.Method + " " + r.URL.Path
		body, _ := io.ReadAll(r.Body)
		fake.requests = append(fake.requests, strings.TrimSpace(request+" "+string(body)))
		fake.tokens = append(fake.tokens, r.Header.Get("Authorization"))
		found, expected := answers[request]
		if !expected {
			t.Errorf("unexpected request: %s", request)
		}
		w.WriteHeader(found.status)
		_, _ = io.WriteString(w, found.body)
	}))
	t.Cleanup(server.Close)
	caFile := filepath.Join(t.TempDir(), "ca.crt")
	writeFile(t, caFile, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})))
	writeFile(t, fake.tokenFile, "first\n")
	client, err := agones.NewClient(agones.Cluster{Server: server.URL + "/", Namespace: "games", TokenFile: fake.tokenFile, CAFile: caFile})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	fake.client = client
	return fake
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestOpenAsksForTheServerOfTheMatch(t *testing.T) {
	cluster := newCluster(t, map[string]answer{allocations: {http.StatusCreated, allocated}})

	server, err := cluster.client.Open(t.Context(), session.Session{ID: "match", Fleet: "duos", Teams: [][]string{{"a", "b"}, {"c"}}})

	if want := (session.Server{Name: "duos-1", Address: "10.0.0.1", Port: 7152}); server != want || err != nil {
		t.Fatalf("server = %+v, err = %v, want %+v", server, err, want)
	}
	want := allocations + ` {"apiVersion":"allocation.agones.dev/v1","kind":"GameServerAllocation","spec":{` +
		`"selectors":[{"gameServerState":"Allocated","matchLabels":{"lexy.dev/match":"match"}},{"gameServerState":"Ready","matchLabels":{"agones.dev/fleet":"duos"}}],` +
		`"metadata":{"labels":{"lexy.dev/match":"match"},"annotations":{"lexy.dev/players":"[[\"a\",\"b\"],[\"c\"]]"}}}}`
	if len(cluster.requests) != 1 || cluster.requests[0] != want {
		t.Fatalf("requests = %q, want %q", cluster.requests, want)
	}
}

func TestOpenReportsWhatWentWrong(t *testing.T) {
	tests := map[string]struct {
		answer answer
		want   string
	}{
		"no server is free": {answer{http.StatusCreated, unallocated}, session.ErrNoServer.Error()},
		"another state":     {answer{http.StatusCreated, `{"status":{"state":"Contention"}}`}, `"Contention"`},
		"no ports":          {answer{http.StatusCreated, `{"status":{"state":"Allocated","gameServerName":"duos-1"}}`}, "duos-1: the game server has no port"},
		"refused":           {answer{http.StatusForbidden, "forbidden" + strings.Repeat(".", 1000)}, "the cluster answered 403: forbidden"},
		"not an allocation": {answer{http.StatusCreated, "<html>"}, "read the allocation"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := newCluster(t, map[string]answer{allocations: test.answer}).client.Open(t.Context(), session.Session{ID: "match"})

			if err == nil || !strings.Contains(err.Error(), test.want) || len(err.Error()) > 400 {
				t.Fatalf("err = %v, want it to mention %q", err, test.want)
			}
			if got := errors.Is(err, session.ErrNoServer); got != (name == "no server is free") {
				t.Fatalf("no server = %v: %v", got, err)
			}
		})
	}
}

func TestTheTokenCanBeRotated(t *testing.T) {
	cluster := newCluster(t, map[string]answer{allocations: {http.StatusCreated, allocated}})

	for _, token := range []string{"first", "second"} {
		writeFile(t, cluster.tokenFile, token)
		if _, err := cluster.client.Open(t.Context(), session.Session{ID: "match"}); err != nil {
			t.Fatalf("Open: %v", err)
		}
	}

	if got := strings.Join(cluster.tokens, ", "); got != "Bearer first, Bearer second" {
		t.Fatalf("tokens = %q", got)
	}
}

func TestClose(t *testing.T) {
	tests := map[string]struct {
		answers  map[string]answer
		requests int
		failed   bool
	}{
		"running":             {map[string]answer{allocations: {http.StatusCreated, allocated}, gameServer: {http.StatusOK, "{}"}}, 2, false},
		"already closed":      {map[string]answer{allocations: {http.StatusCreated, unallocated}}, 1, false},
		"closed at that time": {map[string]answer{allocations: {http.StatusCreated, allocated}, gameServer: {http.StatusNotFound, "{}"}}, 2, false},
		"search refused":      {map[string]answer{allocations: {http.StatusForbidden, ""}}, 1, true},
		"delete refused":      {map[string]answer{allocations: {http.StatusCreated, allocated}, gameServer: {http.StatusForbidden, ""}}, 2, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			cluster := newCluster(t, test.answers)

			err := cluster.client.Close(t.Context(), "match")

			if (err != nil) != test.failed || len(cluster.requests) != test.requests {
				t.Fatalf("err = %v after %q", err, cluster.requests)
			}
			if strings.Contains(cluster.requests[0], "Ready") {
				t.Fatalf("closing can take a free server: %s", cluster.requests[0])
			}
		})
	}
}

func TestNewClientNeedsACertificate(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "ca.crt")
	writeFile(t, empty, "not a certificate")

	for _, path := range []string{empty, "missing"} {
		if _, err := agones.NewClient(agones.Cluster{CAFile: path}); err == nil {
			t.Errorf("%s was accepted", path)
		}
	}
}
