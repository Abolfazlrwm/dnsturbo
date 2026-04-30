package main

import "errors"

var (
	errHelloQueueFull   = errors.New("hello: queue full")
	errHandshakeTimeout = errors.New("hello: handshake timeout")
	errShutdown         = errors.New("shutdown")
)
