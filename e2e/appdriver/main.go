// Command appdriver drives internal/desktop, everything the window does apart from drawing,
// for the end-to-end tests: each command is what a person clicks in the window.
//
//	appdriver login -server URL [-key KEY] [-service] EMAIL
//	appdriver logout
//	appdriver rename NICKNAME
//	appdriver create-room NAME
//	appdriver join-room CODE
//	appdriver room-on ID
//	appdriver room-off ID
//	appdriver rooms
//	appdriver open
//	appdriver send PATH...
//	appdriver send-again PATH...
//	appdriver receive CODE
//	appdriver discord
//	appdriver saved-token
//
// login types KEY only if the app asks for one, then each line of its input as the email's code,
// until one signs in or the login is over; -service waits for the service first, which may hold a
// v1 token. open stays open until killed, as the window does. rooms prints one line per member of each room:
// room id, nickname, status. send-again, once its send fails, asks for another code for the same
// files and follows that one.
//
// It reads and saves the account where the app does, under XDG_CONFIG_HOME, and reaches the
// service on its socket. It prints what happens and exits nonzero when the click fails.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/desktop"
)

// waitTimeout bounds each wait on the service: its hello, its room interface, Discord's tunnel.
const waitTimeout = 30 * time.Second

// events keeps what the app emits for the commands that wait on it.
type events struct {
	transfers chan []desktop.Transfer
}

func (e *events) Emit(name string, data any) {
	if name != desktop.EventTransfers {
		return
	}
	select {
	case e.transfers <- data.([]desktop.Transfer):
	default:
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: appdriver login|logout|rename|create-room|join-room|room-on|room-off|rooms|open|send|send-again|receive|discord|saved-token ...")
		os.Exit(2)
	}
	ev := &events{transfers: make(chan []desktop.Transfer, 1024)}
	app := desktop.New(ev, nil)
	if err := run(app, ev, os.Args[1], os.Args[2:]); err != nil {
		fmt.Println("failed:", err)
		os.Exit(1)
	}
}

func run(app *desktop.App, ev *events, cmd string, args []string) error {
	switch cmd {
	case "login":
		return login(app, args)
	case "logout":
		if err := app.Logout(); err != nil {
			return err
		}
		fmt.Println("signed out")
		return nil
	case "rename":
		if err := app.UpdateNickname(args[0]); err != nil {
			return err
		}
		fmt.Println("renamed to", app.State().Account.Nickname, app.State().HostName)
		return nil
	case "create-room":
		room, err := app.CreateRoom(args[0], 0)
		if err != nil {
			return err
		}
		fmt.Println("room code", room.Code)
		return nil
	case "join-room":
		room, err := app.JoinRoom(args[0])
		if err != nil {
			return err
		}
		fmt.Println("joined", room.Name)
		return nil
	case "room-on":
		return switchRoom(app, args[0], true)
	case "room-off":
		return switchRoom(app, args[0], false)
	case "rooms":
		return listRooms(app)
	case "open":
		if err := start(app); err != nil {
			return err
		}
		fmt.Println("open")
		select {}
	case "send":
		_, err := send(app, ev, args)
		return err
	case "send-again":
		return sendAgain(app, ev, args)
	case "receive":
		return receive(app, ev, args[0])
	case "discord":
		return discord(app)
	case "saved-token":
		if err := greet(app); err != nil {
			return err
		}
		fmt.Println("saved connection token:", app.State().SavedConnectionToken)
		return nil
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func login(app *desktop.App, args []string) error {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	server := fs.String("server", "", "")
	key := fs.String("key", "", "")
	service := fs.Bool("service", false, "")
	_ = fs.Parse(args)
	if *service {
		if err := greet(app); err != nil {
			return err
		}
	}
	form := desktop.LoginForm{Server: *server, Email: fs.Arg(0)}
	started, err := app.StartLogin(form)
	if err == nil && started.KeyRequired {
		fmt.Println("access key asked for;", started.KeyProblem)
		if *key == "" {
			return errors.New("no key to give")
		}
		form.AccessKey = *key
		started, err = app.StartLogin(form)
	}
	if err != nil {
		return err
	}
	fmt.Println("email sent to", started.Email)
	for codes := bufio.NewScanner(os.Stdin); codes.Scan(); {
		refusal := app.EnterCode(codes.Text())
		if refusal.Error == "" {
			fmt.Printf("signed in as %s, nickname %q\n", app.State().Account.Email, app.State().Account.Nickname)
			return nil
		}
		fmt.Println("code refused:", refusal.Error)
		if refusal.Over {
			return errors.New("the login is over")
		}
	}
	return errors.New("no more codes")
}

// switchRoom turns the room on or off, and waits until its address is on the interface or gone.
func switchRoom(app *desktop.App, id string, on bool) error {
	if err := start(app); err != nil {
		return err
	}
	list, err := app.Rooms()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(r apiclient.Room) bool { return r.ID == id })
	if i < 0 {
		return fmt.Errorf("not a member of room %s", id)
	}
	subnet, err := netip.ParsePrefix(list[i].Subnet)
	if err != nil {
		return err
	}
	if err := app.SwitchRoom(id, on); err != nil {
		return err
	}
	if err := until(app, "the switched room", func(st desktop.State) (bool, error) {
		connected := slices.ContainsFunc(st.Network.Addresses, func(address string) bool {
			prefix, err := netip.ParsePrefix(address)
			return err == nil && subnet.Contains(prefix.Addr())
		})
		return st.Network.State == desktop.NetworkConnected && connected == on, nil
	}); err != nil {
		return err
	}
	fmt.Println("switched", id)
	return nil
}

func listRooms(app *desktop.App) error {
	list, err := app.Rooms()
	if err != nil {
		return err
	}
	for _, room := range list {
		for _, m := range room.Members {
			status := "offline"
			switch {
			case m.Online:
				status = "online"
			case m.SwitchedOff:
				status = "switched off"
			}
			fmt.Println(room.ID, m.Nickname, status)
		}
	}
	return nil
}

// send returns the transfer also when it stops.
func send(app *desktop.App, ev *events, paths []string) (desktop.Transfer, error) {
	if err := greet(app); err != nil {
		return desktop.Transfer{}, err
	}
	t, err := app.SendFiles(paths)
	if err != nil {
		return t, err
	}
	return t, followSend(ev, t)
}

func sendAgain(app *desktop.App, ev *events, paths []string) error {
	stopped, err := send(app, ev, paths)
	if err == nil {
		return nil
	}
	fmt.Println("stopped:", err)
	t, err := app.ResendFiles(stopped.ID)
	if err != nil {
		return err
	}
	return followSend(ev, t)
}

func followSend(ev *events, t desktop.Transfer) error {
	fmt.Println("code", t.Code)
	claimed := false
	t, err := follow(ev, t.ID, func(t desktop.Transfer) {
		if !claimed && t.Peer != "" {
			claimed = true
			fmt.Println("claimed by", t.Peer)
		}
	})
	if err != nil {
		return err
	}
	fmt.Printf("sent %d files to %s\n", t.Files, t.Peer)
	return nil
}

func receive(app *desktop.App, ev *events, code string) error {
	if err := greet(app); err != nil {
		return err
	}
	t, err := app.ClaimTransfer(code)
	if err != nil {
		return err
	}
	fmt.Printf("offer from %s: %d files\n", t.Peer, t.Files)
	if err := app.AcceptTransfer(t.ID); err != nil {
		return err
	}
	t, err = follow(ev, t.ID, func(t desktop.Transfer) {
		if p := t.Progress; p != nil && p.Total > 0 {
			fmt.Printf("progress %d%%\n", p.Done*100/p.Total)
		}
	})
	if err != nil {
		return err
	}
	fmt.Println("saved in", t.Dir)
	return nil
}

// greet follows the service until it says hello.
func greet(app *desktop.App) error {
	app.Start(context.Background())
	return until(app, "the service's hello", func(st desktop.State) (bool, error) {
		return st.Discord.Phase != "" && st.Network.State != desktop.NetworkNoService, nil
	})
}

// start follows the service until its room interface is up.
func start(app *desktop.App) error {
	if err := greet(app); err != nil {
		return err
	}
	return until(app, "the room interface", func(st desktop.State) (bool, error) {
		return st.Network.State == desktop.NetworkConnected, nil
	})
}

// discord turns Discord's tunnel on, as its button does, until Discord is in it.
func discord(app *desktop.App) error {
	if err := greet(app); err != nil {
		return err
	}
	if err := app.DiscordConnect(); err != nil {
		return err
	}
	if err := until(app, "Discord in the tunnel", func(st desktop.State) (bool, error) {
		if d := st.Discord; d.Phase == control.PhaseIdle && d.Error != "" {
			return false, errors.New(d.Error)
		}
		return st.Discord.Healthy && st.Discord.Tunneled, nil
	}); err != nil {
		return err
	}
	fmt.Println("discord tunneled")
	return nil
}

// until polls the app's state until done says so or fails.
func until(app *desktop.App, what string, done func(desktop.State) (bool, error)) error {
	for deadline := time.Now().Add(waitTimeout); ; time.Sleep(100 * time.Millisecond) {
		ok, err := done(app.State())
		if ok || err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("never saw %s: %+v", what, app.State())
		}
	}
}

// follow reports each change of the transfer id until it ends, which it returns.
func follow(ev *events, id string, change func(desktop.Transfer)) (desktop.Transfer, error) {
	for list := range ev.transfers {
		for _, t := range list {
			if t.ID != id {
				continue
			}
			change(t)
			switch t.Stage {
			case desktop.StageDone:
				return t, nil
			case desktop.StageFailed:
				return t, errors.New(t.Error)
			case desktop.StageCancelled:
				return t, errors.New("cancelled")
			}
		}
	}
	return desktop.Transfer{}, errors.New("the app stopped reporting")
}
