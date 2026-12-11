//go:build linux

package mobile

import (
	"context"
	"errors"
	"net/netip"
	"strings"

	"golang.zx2c4.com/wireguard/tun"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/statustext"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transport/vpnservice"
)

const (
	RoomsConnecting = int(roomsupervisor.StateConnecting)
	RoomsConnected  = int(roomsupervisor.StateConnected)
	RoomsRetrying   = int(roomsupervisor.StateRetrying)
	RoomsSignedOut  = int(roomsupervisor.StateSignedOut)
	RoomsStopped    = int(roomsupervisor.StateStopped)
)

// RoomsHost is the app's VpnService for the room network. Android runs one
// VPN at a time, so it and Discord's tunnel take turns.
type RoomsHost interface {
	// EstablishRooms creates the VPN interface for every app but this one
	// (whose sockets carry the room traffic) and returns its descriptor, which
	// Go then owns. addresses and routes are comma-separated prefixes. It is
	// called again whenever the addresses change.
	EstablishRooms(addresses, routes string, mtu int) (int, error)
	// UpdateRooms receives every status change, from a Go thread.
	UpdateRooms(status *RoomsStatus)
}

// RoomsStatus is roomsupervisor.Status in the words the screen shows.
// Addresses and Direct (account ids reached without the relay) are comma-separated.
type RoomsStatus struct {
	State     int
	Label     string
	Addresses string
	Direct    string
	LastError string
}

// RoomsSession is the room network from StartRooms to Stop.
type RoomsSession struct {
	sup    *roomsupervisor.Supervisor
	cancel context.CancelFunc
	done   chan struct{}
}

// StartRooms brings the room network up with the signed-in account.
func StartRooms(device string, host RoomsHost) (*RoomsSession, error) {
	sess, ok := apiclient.LoadSession()
	if !ok {
		return nil, errors.New("entre na sua conta primeiro")
	}
	sup := roomsupervisor.New(roomsupervisor.Options{
		API:   sess.Client(),
		Label: device,
		Open: func() (roomsupervisor.Interface, error) {
			return openRooms(host)
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	r := &RoomsSession{sup: sup, cancel: cancel, done: make(chan struct{})}
	go func() { _ = sup.Run(ctx) }()
	go func() {
		defer close(r.done)
		for st := range sup.Updates() {
			if st.State == roomsupervisor.StateSignedOut {
				apiclient.ForgetSession()
			}
			host.UpdateRooms(roomsStatus(st))
		}
	}()
	return r, nil
}

// Refresh picks up a room change made here at once.
func (r *RoomsSession) Refresh() { r.sup.Refresh() }

// Stop takes the network down and tells the server, returning once done.
func (r *RoomsSession) Stop() {
	r.cancel()
	<-r.done
}

func openRooms(host RoomsHost) (*rooms.Device, error) {
	swap := rooms.NewSwapTUN(vpnservice.MaxMTU)
	return rooms.OpenTUN(swap, func(addresses []netip.Prefix) error {
		fd, err := host.EstablishRooms(joinPrefixes(addresses), joinPrefixes(rooms.Routes(addresses)), vpnservice.MaxMTU)
		if err != nil {
			return errors.New("o Android não criou a VPN das salas: " + err.Error())
		}
		t, _, err := tun.CreateUnmonitoredTUNFromFD(fd)
		if err != nil {
			return err
		}
		swap.Swap(t)
		return nil
	})
}

func roomsStatus(st roomsupervisor.Status) *RoomsStatus {
	out := &RoomsStatus{
		State:     int(st.State),
		Label:     statustext.RoomsLabel(st.State),
		Addresses: joinPrefixes(st.Addresses),
		Direct:    strings.Join(st.Direct, ","),
	}
	if st.LastError != nil {
		out.LastError = translated(st.LastError).Error()
	}
	return out
}

func joinPrefixes(list []netip.Prefix) string {
	parts := make([]string, len(list))
	for i, p := range list {
		parts[i] = p.String()
	}
	return strings.Join(parts, ",")
}

// ConnectAccount runs Discord's tunnel with the signed-in account instead of a
// connection token. A session the server refused is forgotten.
func ConnectAccount(label string, host Host) (*Session, error) {
	sess, ok := apiclient.LoadSession()
	if !ok {
		return nil, errors.New("entre na sua conta primeiro")
	}
	prov := profile.Provisioning{Server: sess.Server, Session: sess.Token, Label: label}
	source, err := profile.Open("", prov)
	if profile.IsRefusal(err) {
		apiclient.ForgetSession()
		return nil, errors.New("sua sessão expirou; entre de novo")
	}
	// Any other failure leaves the supervisor retrying, as with a token.
	s := &Session{label: label, server: hostOf(sess.Server)}
	s.start(supervisor.Options{Provision: prov, Source: source}, host, profile.LeaseOrigin)
	return s, nil
}

func hostOf(server string) string {
	return strings.TrimPrefix(strings.TrimPrefix(server, "https://"), "http://")
}

func RoomsStateLabel(state int) string { return statustext.RoomsLabel(roomsupervisor.State(state)) }
