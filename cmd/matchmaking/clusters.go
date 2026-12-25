package main

import (
	"errors"
	"fmt"
	"os"

	"go.yaml.in/yaml/v4"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/session/agones"
)

var (
	errRepeatedCluster   = errors.New("two clusters have the same region")
	errIncompleteCluster = errors.New("a cluster needs server, namespace, tokenFile and caFile")
	errMissingCluster    = errors.New("the queue has a fleet, and LEXY_CLUSTER_FILE has no cluster for its region")
)

type clusterFile struct {
	Clusters []struct {
		Region    matchmaking.Region `yaml:"region"`
		Server    string             `yaml:"server"`
		Namespace string             `yaml:"namespace"`
		TokenFile string             `yaml:"tokenFile"`
		CAFile    string             `yaml:"caFile"`
	} `yaml:"clusters"`
}

func readClusters(path string, queues map[matchmaking.QueueName]matchmaking.Queue) (map[matchmaking.Region]*agones.Client, error) {
	clients, err := connectClusters(path)
	if err != nil {
		return nil, err
	}
	for name, queue := range queues {
		if queue.Fleet() == "" {
			continue
		}
		for _, region := range queue.Regions() {
			if _, found := clients[region]; !found {
				return nil, fmt.Errorf("%w: queue %q, region %q", errMissingCluster, name, region)
			}
		}
	}
	return clients, nil
}

func connectClusters(path string) (map[matchmaking.Region]*agones.Client, error) {
	clients := make(map[matchmaking.Region]*agones.Client)
	if path == "" {
		return clients, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file clusterFile
	if err := yaml.Load(data, &file, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("parse the clusters: %w", err)
	}
	for _, cluster := range file.Clusters {
		if _, repeated := clients[cluster.Region]; repeated {
			return nil, fmt.Errorf("%w: %q", errRepeatedCluster, cluster.Region)
		}
		if cluster.Server == "" || cluster.Namespace == "" || cluster.TokenFile == "" || cluster.CAFile == "" {
			return nil, fmt.Errorf("%w: region %q", errIncompleteCluster, cluster.Region)
		}
		client, err := agones.NewClient(agones.Cluster{
			Server: cluster.Server, Namespace: cluster.Namespace, TokenFile: cluster.TokenFile, CAFile: cluster.CAFile,
		})
		if err != nil {
			return nil, fmt.Errorf("cluster of region %q: %w", cluster.Region, err)
		}
		clients[cluster.Region] = client
	}
	return clients, nil
}
