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
//	appdriver discord
//	appdriver open-discord
//	appdriver saved-token
//
// login types KEY only if the app asks for one, then each line of its input as the email's code,
// until one signs in or the login is over; -service waits for the service first, which may hold a
// v1 token. open stays open until killed, as the window does, and open-discord
// too, after what discord does. rooms prints one line per member of
// each room: room id, nickname, status.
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

// noWindow drops what the app tells its window: the commands read the app's state instead.
type noWindow struct{}

func (noWindow) Emit(string, any) {}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: appdriver login|logout|rename|create-room|join-room|room-on|room-off|rooms|open|discord|open-discord|saved-token ...")
		os.Exit(2)
	}
	app := desktop.New(noWindow{}, nil)
	if err := run(app, os.Args[1], os.Args[2:]); err != nil {
		fmt.Println("failed:", err)
		os.Exit(1)
	}
}

func run(app *desktop.App, cmd string, args []string) error {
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
	case "discord":
		return discord(app)
	case "open-discord":
		if err := discord(app); err != nil {
			return err
		}
		select {}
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
