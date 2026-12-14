package transferflow

import (
	"context"
	"slices"
	"sync"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
)

// ServicePairs is the service's room interface, over a control connection: send carries the
// requests, and whoever reads the connection's events passes each rooms status to Update.
// The service drops the pairs when that connection closes.
type ServicePairs struct {
	send    func(control.Request) error
	mu      sync.Mutex
	status  control.RoomsStatus
	changed chan struct{} // closed, and replaced, on every Update
}

func NewServicePairs(send func(control.Request) error) *ServicePairs {
	return &ServicePairs{send: send, changed: make(chan struct{})}
}

func (p *ServicePairs) Update(st control.RoomsStatus) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status = st
	close(p.changed)
	p.changed = make(chan struct{})
}

func (p *ServicePairs) Set(pair roomsupervisor.Pair) error {
	return p.send(control.Request{Op: control.OpPairSet, Pair: &pair})
}

func (p *ServicePairs) Remove(id string) {
	_ = p.send(control.Request{Op: control.OpPairRemove, PairID: id})
}

func (p *ServicePairs) WaitDirect(ctx context.Context, id string) error {
	for {
		p.mu.Lock()
		direct, changed := slices.Contains(p.status.DirectPairs, id), p.changed
		p.mu.Unlock()
		if direct {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}
