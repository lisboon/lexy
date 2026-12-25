package agones

import (
	"fmt"

	"github.com/lisboon/lexy/internal/session"
)

type allocation struct {
	APIVersion string         `json:"apiVersion"`
	Kind       string         `json:"kind"`
	Spec       allocationSpec `json:"spec"`
}

type allocationSpec struct {
	Selectors []selector `json:"selectors"`
	Metadata  metadata   `json:"metadata"`
}

type selector struct {
	State  string            `json:"gameServerState"`
	Labels map[string]string `json:"matchLabels"`
}

type metadata struct {
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

type allocationResult struct {
	Status struct {
		State          string `json:"state"`
		GameServerName string `json:"gameServerName"`
		Address        string `json:"address"`
		Ports          []struct {
			Port int32 `json:"port"`
		} `json:"ports"`
	} `json:"status"`
}

func (r allocationResult) server() (session.Server, error) {
	switch r.Status.State {
	case "Allocated":
		if len(r.Status.Ports) == 0 {
			return session.Server{}, fmt.Errorf("%s: %w", r.Status.GameServerName, errNoPort)
		}
		return session.Server{Name: r.Status.GameServerName, Address: r.Status.Address, Port: r.Status.Ports[0].Port}, nil
	case "UnAllocated":
		return session.Server{}, session.ErrNoServer
	default:
		return session.Server{}, fmt.Errorf("the allocation ended as %q", r.Status.State)
	}
}
