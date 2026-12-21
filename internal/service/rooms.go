//go:build (linux && !android) || windows

package service

import (
	"context"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
)

// roomsRun is the room interface the service holds, apart from Discord's tunnel.
type roomsRun struct {
	cancel context.CancelFunc
	done   chan struct{}
	sup    *roomsupervisor.Supervisor
}

func (s *Service) roomsUp(req *control.AccountSession, switchedOff []string) {
	if req == nil || req.Session == "" {
		return
	}
	s.roomsDown()

	api := roomsupervisor.API(&apiclient.Client{Server: req.Server, Session: req.Session})
	if s.opts.RoomsAPI != nil {
		api = s.opts.RoomsAPI(req.Server, req.Session)
	}
	sup := roomsupervisor.New(roomsupervisor.Options{API: api, Label: req.Label, SwitchedOff: switchedOff, Open: s.opts.OpenRooms})
	ctx, cancel := context.WithCancel(s.ctx)
	run := &roomsRun{cancel: cancel, done: make(chan struct{}), sup: sup}
	s.mu.Lock()
	s.rooms = run
	for _, p := range s.pairs {
		sup.SetPair(p.Pair)
	}
	s.mu.Unlock()

	go func() {
		for st := range sup.Updates() {
			status := control.RoomsStatusFrom(st)
			s.mu.Lock()
			s.roomsStatus = &status
			s.mu.Unlock()
			s.broadcast(control.Event{Rooms: &status})
		}
	}()
	go func() {
		defer close(run.done)
		_ = sup.Run(ctx)
	}()
}

// roomsDown takes the interface down and waits until the server was told.
func (s *Service) roomsDown() {
	s.mu.Lock()
	run := s.rooms
	s.rooms = nil
	s.mu.Unlock()
	if run == nil {
		return
	}
	run.cancel()
	<-run.done
}

func (s *Service) roomsRefresh() {
	s.mu.Lock()
	run := s.rooms
	s.mu.Unlock()
	if run != nil {
		run.sup.Refresh()
	}
}

func (s *Service) roomsSelect(switchedOff []string) {
	s.mu.Lock()
	run := s.rooms
	s.mu.Unlock()
	if run != nil {
		run.sup.SelectRooms(switchedOff)
	}
}

// ownedPair is a transfer's pair and the client it lasts for.
type ownedPair struct {
	roomsupervisor.Pair
	owner *client
}

// setPair puts the pair on the room interface, now if it is up or when it comes up. A pair
// stays its client's: another client can't replace it.
func (s *Service) setPair(cl *client, p *roomsupervisor.Pair) {
	if p == nil || !p.Valid() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.pairs[p.ID]; ok && old.owner != cl {
		return
	}
	if s.rooms != nil && !s.rooms.sup.SetPair(*p) {
		return
	}
	s.pairs[p.ID] = ownedPair{Pair: *p, owner: cl}
}

func (s *Service) removePair(cl *client, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.pairs[id]; ok && p.owner == cl {
		s.forgetPair(id)
	}
}

// dropPairsOf removes the pairs a client set: a transfer ends with the app or command running it.
func (s *Service) dropPairsOf(cl *client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.pairs {
		if p.owner == cl {
			s.forgetPair(id)
		}
	}
}

// forgetPair takes the pair off the interface. Callers hold mu.
func (s *Service) forgetPair(id string) {
	delete(s.pairs, id)
	if s.rooms != nil {
		s.rooms.sup.RemovePair(id)
	}
}
