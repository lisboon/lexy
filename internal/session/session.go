package session

import "errors"

var ErrNoServer = errors.New("session: no game server is free")

type ID string

type Session struct {
	ID    ID
	Fleet string
	Teams [][]string
}

type Server struct {
	Name    string
	Address string
	Port    int32
}
