package agones_test

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/session"
	"github.com/lisboon/lexy/internal/session/agones"
)

const (
	allocations = "POST /apis/allocation.agones.dev/v1/namespaces/games/gameserverallocations"
	gameServers = "DELETE /apis/agones.dev/v1/namespaces/games/gameservers?labelSelector=lexy.dev%2Fmatch%3Dmatch"
	servers     = "GET /apis/agones.dev/v1/namespaces/games/gameservers?includeObject=None"
	allocated   = `{"status":{"state":"Allocated","gameServerName":"duos-1","address":"10.0.0.1","ports":[{"name":"game","port":7152},{"name":"query","port":7153}]}}`
	unallocated = `{"status":{"state":"UnAllocated"}}`
)

type answer struct {
	status int
	body   string
}

type cluster struct {
	client   *agones.Client
	settings agones.Cluster
	listener *listener
	requests []string
	tokens   []string
	accepted []string
}

func newCluster(t *testing.T, answers map[string]answer) *cluster {
	t.Helper()
	fake := &cluster{}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := r.Method + " " + r.URL.RequestURI()
		body, _ := io.ReadAll(r.Body)
		fake.requests = append(fake.requests, strings.TrimSpace(request+" "+string(body)))
		fake.tokens = append(fake.tokens, r.Header.Get("Authorization"))
		fake.accepted = append(fake.accepted, r.Header.Get("Accept"))
		found, expected := answers[request]
		if !expected {
			t.Errorf("unexpected request: %s", request)
		}
		w.WriteHeader(found.status)
		_, _ = io.WriteString(w, found.body)
	}))
	fake.listener = &listener{Listener: server.Listener}
	server.Listener = fake.listener
	server.EnableHTTP2 = true
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	folder := t.TempDir()
	fake.settings = agones.Cluster{Server: server.URL + "/", Namespace: "games", TokenFile: filepath.Join(folder, "token"), CAFile: filepath.Join(folder, "ca.crt")}
	writeFile(t, fake.settings.CAFile, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})))
	writeFile(t, fake.settings.TokenFile, "first\n")
	client, err := agones.NewClient(fake.settings)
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
		writeFile(t, cluster.settings.TokenFile, token)
		if _, err := cluster.client.Open(t.Context(), session.Session{ID: "match"}); err != nil {
			t.Fatalf("Open: %v", err)
		}
	}

	if got := strings.Join(cluster.tokens, ", "); got != "Bearer first, Bearer second" {
		t.Fatalf("tokens = %q", got)
	}
}

func TestCloseDeletesEveryServerOfTheMatch(t *testing.T) {
	for status, closed := range map[int]bool{http.StatusOK: true, http.StatusForbidden: false} {
		cluster := newCluster(t, map[string]answer{gameServers: {status, "{}"}})

		err := cluster.client.Close(t.Context(), "match")

		if (err == nil) != closed || !slices.Equal(cluster.requests, []string{gameServers}) {
			t.Errorf("%d: err = %v after %q", status, err, cluster.requests)
		}
	}
}

func TestListServersReadsTheirNames(t *testing.T) {
	tests := map[string]struct {
		answer answer
		names  []string
		want   string
	}{
		"servers":     {answer{http.StatusOK, `{"kind":"Table","rows":[{"cells":["duos-1","Allocated",7152],"object":null},{"cells":["duos-2","Ready",7153]}]}`}, []string{"duos-1", "duos-2"}, ""},
		"no servers":  {answer{http.StatusOK, `{"kind":"Table","rows":[]}`}, nil, ""},
		"refused":     {answer{http.StatusForbidden, "forbidden"}, nil, "the cluster answered 403: forbidden"},
		"cut":         {answer{http.StatusOK, `{"kind":"Table","rows":[{"cells":["duos-1"]},`}, nil, "read the servers"},
		"no cells":    {answer{http.StatusOK, `{"kind":"Table","rows":[{"cells":[]}]}`}, nil, "no names"},
		"not a name":  {answer{http.StatusOK, `{"kind":"Table","rows":[{"cells":[1]}]}`}, nil, "no names"},
		"not a table": {answer{http.StatusOK, `{"kind":"GameServerList","items":[{"metadata":{"name":"duos-1"}}]}`}, nil, "not a table"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			cluster := newCluster(t, map[string]answer{servers: test.answer})

			names, err := cluster.client.ListServers(t.Context())

			if (err == nil) != (test.want == "") || err != nil && !strings.Contains(err.Error(), test.want) {
				t.Fatalf("err = %v, want %q", err, test.want)
			}
			if !slices.Equal(names, test.names) {
				t.Fatalf("names = %q, want %q", names, test.names)
			}
			if want := "application/json;as=Table;g=meta.k8s.io;v=v1"; !slices.Equal(cluster.accepted, []string{want}) {
				t.Fatalf("accepted = %q, want %q", cluster.accepted, want)
			}
		})
	}
}

func TestAnotherCertificateIsRefused(t *testing.T) {
	cluster := newCluster(t, nil)
	cluster.settings.Server = strings.Replace(cluster.settings.Server, "127.0.0.1", "localhost", 1)
	client, err := agones.NewClient(cluster.settings)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	err = client.Close(t.Context(), "match")

	if wrongName := new(x509.HostnameError); !errors.As(err, wrongName) || len(cluster.tokens) != 0 {
		t.Fatalf("err = %v, tokens = %q, want the certificate refused", err, cluster.tokens)
	}
}

type mutedConn struct {
	net.Conn
	muted atomic.Bool
}

func (c *mutedConn) Write(content []byte) (int, error) {
	if c.muted.Load() {
		return len(content), nil
	}
	return c.Conn.Write(content)
}

type listener struct {
	net.Listener
	last atomic.Pointer[mutedConn]
}

func (l *listener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	accepted := &mutedConn{Conn: conn}
	l.last.Store(accepted)
	return accepted, nil
}

func TestAConnectionThatStoppedAnsweringIsReplaced(t *testing.T) {
	cluster := newCluster(t, map[string]answer{gameServers: {http.StatusOK, "{}"}})
	closeSession := func() error {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		return cluster.client.Close(ctx, "match")
	}
	if err := closeSession(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	cluster.listener.last.Load().muted.Store(true)
	if err := closeSession(); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close = %v, want no answer", err)
	}

	time.Sleep(5 * time.Second)

	if err := closeSession(); err != nil {
		t.Fatalf("Close = %v, want a new connection", err)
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
