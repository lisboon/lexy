package natstest

import (
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const port = "4222/tcp"

func Start(t *testing.T, options ...string) (address string) {
	t.Helper()
	container, err := testcontainers.Run(t.Context(), "nats:2.15.4-alpine",
		testcontainers.WithCmd(append([]string{"--jetstream"}, options...)...),
		testcontainers.WithExposedPorts(port),
		testcontainers.WithWaitStrategy(wait.ForListeningPort(port)),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("start NATS: %v", err)
	}
	address, err = container.PortEndpoint(t.Context(), port, "")
	if err != nil {
		t.Fatalf("read the address of NATS: %v", err)
	}
	return address
}
