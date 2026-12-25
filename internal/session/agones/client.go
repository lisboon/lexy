package agones

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/lisboon/lexy/internal/session"
)

const (
	matchLabel        = "lexy.dev/match"
	fleetLabel        = "agones.dev/fleet"
	playersAnnotation = "lexy.dev/players"
	maxAnswer         = 1 << 20
	maxErrorText      = 300
)

var (
	errNoCertificate = errors.New("the file has no certificate")
	errNoPort        = errors.New("the game server has no port")
)

type Cluster struct {
	Server    string
	Namespace string
	TokenFile string
	CAFile    string
}

type Client struct {
	http        *http.Client
	allocations string
	gameServers string
	tokenFile   string
}

func NewClient(cluster Cluster) (*Client, error) {
	certificates, err := os.ReadFile(cluster.CAFile)
	if err != nil {
		return nil, err
	}
	trusted := x509.NewCertPool()
	if !trusted.AppendCertsFromPEM(certificates) {
		return nil, fmt.Errorf("%s: %w", cluster.CAFile, errNoCertificate)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: trusted, MinVersion: tls.VersionTLS12}

	path := "/v1/namespaces/" + url.PathEscape(cluster.Namespace)
	server := strings.TrimSuffix(cluster.Server, "/") + "/apis/"
	return &Client{
		http:        &http.Client{Transport: transport},
		allocations: server + "allocation.agones.dev" + path + "/gameserverallocations",
		gameServers: server + "agones.dev" + path + "/gameservers/",
		tokenFile:   cluster.TokenFile,
	}, nil
}

func (c *Client) Open(ctx context.Context, opened session.Session) (session.Server, error) {
	players, err := json.Marshal(opened.Teams)
	if err != nil {
		return session.Server{}, err
	}
	return c.allocate(ctx, allocationSpec{
		Selectors: []selector{serverOf(opened.ID), {State: "Ready", Labels: map[string]string{fleetLabel: opened.Fleet}}},
		Metadata: metadata{
			Labels:      map[string]string{matchLabel: string(opened.ID)},
			Annotations: map[string]string{playersAnnotation: string(players)},
		},
	})
}

func (c *Client) Close(ctx context.Context, id session.ID) error {
	server, err := c.allocate(ctx, allocationSpec{Selectors: []selector{serverOf(id)}})
	if errors.Is(err, session.ErrNoServer) {
		return nil
	}
	if err != nil {
		return err
	}
	status, answer, err := c.send(ctx, http.MethodDelete, c.gameServers+url.PathEscape(server.Name), nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusAccepted && status != http.StatusNotFound {
		return statusError(status, answer)
	}
	return nil
}

func (c *Client) allocate(ctx context.Context, spec allocationSpec) (session.Server, error) {
	body, err := json.Marshal(allocation{APIVersion: "allocation.agones.dev/v1", Kind: "GameServerAllocation", Spec: spec})
	if err != nil {
		return session.Server{}, err
	}
	status, answer, err := c.send(ctx, http.MethodPost, c.allocations, body)
	if err != nil {
		return session.Server{}, err
	}
	if status != http.StatusCreated {
		return session.Server{}, statusError(status, answer)
	}
	var result allocationResult
	if err := json.Unmarshal(answer, &result); err != nil {
		return session.Server{}, fmt.Errorf("read the allocation: %w", err)
	}
	return result.server()
}

func (c *Client) send(ctx context.Context, method, address string, body []byte) (int, []byte, error) {
	token, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return 0, nil, err
	}
	request, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	return response.StatusCode, answer, err
}

func serverOf(id session.ID) selector {
	return selector{State: "Allocated", Labels: map[string]string{matchLabel: string(id)}}
}

func statusError(status int, answer []byte) error {
	return fmt.Errorf("the cluster answered %d: %.*s", status, maxErrorText, answer)
}
