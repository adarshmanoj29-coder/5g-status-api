package main

import (
	"context"
	"errors"
)

// ErrNotFound is returned when a subscriber does not exist.
var ErrNotFound = errors.New("subscriber not found")

// ErrExists is returned when adding an IMSI that is already provisioned.
var ErrExists = errors.New("subscriber already exists")

// Subscriber is the public view of an Open5GS subscriber.
// Security keys (K, OPc) are deliberately never returned by the API.
type Subscriber struct {
	IMSI     string  `json:"imsi"`
	Slices   []Slice `json:"slices"`
	AMBRDown string  `json:"ambr_downlink"`
	AMBRUp   string  `json:"ambr_uplink"`
}

// Slice is a network slice (S-NSSAI) with its data networks.
type Slice struct {
	SST  int      `json:"sst"`
	SD   string   `json:"sd,omitempty"`
	DNNs []string `json:"dnns"`
}

// NewSubscriber is the request body for POST /subscribers.
type NewSubscriber struct {
	IMSI string `json:"imsi"`
	K    string `json:"k"`
	OPc  string `json:"opc"`
	DNN  string `json:"dnn"` // optional, defaults to "internet"
	SST  int    `json:"sst"` // optional, defaults to 1
}

// Store is anything that can hold subscribers. MongoDB in production,
// an in-memory fake in tests.
type Store interface {
	Ping(ctx context.Context) error
	List(ctx context.Context) ([]Subscriber, error)
	Get(ctx context.Context, imsi string) (Subscriber, error)
	Add(ctx context.Context, s NewSubscriber) error
}
