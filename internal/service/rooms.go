//go:build (linux && !android) || windows

package service

import (
	"context"
	"time"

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

// up says the interface is up or trying to be: a run ends by itself when the session or the
// server's rooms do.
func (r *roomsRun) up() bool {
	if r == nil {
		return false
	}
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

func (s *Service) roomsUp(req *control.AccountSession, switchedOff []string) {
	if req == nil || req.Session == "" {
		return
	}
	s.changingRooms.Lock()
	defer s.changingRooms.Unlock()
	s.stopRooms()
	s.mu.Lock()
	leaving := s.restart != nil
	s.mu.Unlock()
	if leaving {
		return
	}

	api := roomsupervisor.API(&apiclient.Client{Server: req.Server, Session: req.Session})
	if s.opts.RoomsAPI != nil {
		api = s.opts.RoomsAPI(req.Server, req.Session)
	}
	sup := roomsupervisor.New(roomsupervisor.Options{API: api, Label: req.Label, SwitchedOff: switchedOff, Open: s.opts.OpenRooms, Reports: s.opts.Reports})
	ctx, cancel := context.WithCancel(s.ctx)
	run := &roomsRun{cancel: cancel, done: make(chan struct{}), sup: sup}
	s.mu.Lock()
	s.rooms = run
	s.reportAs(req)
	s.updates.rooms.start(time.Now())
	s.mu.Unlock()

	forwarded := make(chan struct{})
	go func() {
		defer close(forwarded)
		for st := range sup.Updates() {
			status := control.RoomsStatusFrom(st)
			s.mu.Lock()
			s.roomsStatus = &status
			s.mu.Unlock()
			s.broadcast(control.Event{Rooms: &status})
		}
	}()
	go func() {
		_ = sup.Run(ctx)
		// Its last status must not come after the next run's first.
		<-forwarded
		close(run.done)
		s.mu.Lock()
		s.returnAccount()
		s.mu.Unlock()
		s.reconsiderUpdate()
	}()
}

// roomsDown takes the interface down and waits until the server was told.
func (s *Service) roomsDown() {
	s.changingRooms.Lock()
	defer s.changingRooms.Unlock()
	s.stopRooms()
}

// stopRooms needs s.changingRooms held.
func (s *Service) stopRooms() {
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
