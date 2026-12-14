package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
)

const roomsUsage = `Uso: shade rooms [comando]

  list                 suas salas, com os membros (o padrão)
  create NOME [-max N] cria uma sala
  join CÓDIGO          entra numa sala pelo código
  leave SALA           sai de uma sala (pelo nome, código ou id)
  up                   liga a rede das salas neste PC
  down                 desliga a rede das salas
  status               se a rede das salas está ligada e com quem a conexão é direta
`

func runRooms(args []string) int {
	cmd, rest := "list", args
	if len(args) > 0 {
		cmd, rest = args[0], args[1:]
	}
	// These work without an account.
	switch cmd {
	case "-h", "-help", "--help", "help":
		fmt.Print(roomsUsage)
		return 0
	case "down":
		return roomsDown()
	case "status":
		return roomsStatus()
	case "list", "create", "join", "leave", "up":
	default:
		fmt.Fprint(os.Stderr, roomsUsage)
		return 2
	}

	sess, ok := roomsSession(cmd)
	if !ok {
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	api := sess.Client()

	switch cmd {
	case "list":
		return listRooms(ctx, sess, api)
	case "create":
		return createRoom(ctx, api, rest)
	case "join":
		if len(rest) != 1 {
			fmt.Fprint(os.Stderr, roomsUsage)
			return 2
		}
		room, err := api.JoinRoom(ctx, rest[0])
		if err != nil {
			return fail(err)
		}
		fmt.Printf("Você entrou em %s.\n", room.Name)
		refreshRooms()
		return 0
	case "leave":
		if len(rest) != 1 {
			fmt.Fprint(os.Stderr, roomsUsage)
			return 2
		}
		return leaveRoom(ctx, api, rest[0])
	case "up":
		return roomsUp(ctx, sess)
	}
	fmt.Fprint(os.Stderr, roomsUsage)
	return 2
}

// roomsSession is the saved session; for rooms up under sudo, the invoking person's.
func roomsSession(cmd string) (apiclient.Session, bool) {
	if sess, ok := apiclient.LoadSession(); ok {
		return sess, true
	}
	if cmd == "up" {
		if sess, ok := invokingUserSession(); ok {
			return sess, true
		}
	}
	return session()
}

func listRooms(ctx context.Context, sess apiclient.Session, api *apiclient.Client) int {
	list, err := api.Rooms(ctx)
	if err != nil {
		return fail(err)
	}
	if len(list) == 0 {
		fmt.Println("Você ainda não está em nenhuma sala. Crie com: shade rooms create NOME")
		return 0
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for i, room := range list {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s\tcódigo %s\t%d de %d\n", room.Name, room.Code, len(room.Members), room.MaxMembers)
		for _, m := range room.Members {
			var tags []string
			if m.AccountID == sess.Account.ID {
				tags = append(tags, "você")
			}
			if m.Owner {
				tags = append(tags, "dono")
			}
			state := "offline"
			if m.Online {
				state = "online"
			}
			fmt.Fprintf(w, "  %s\t%s\t%s\t%s\n", m.Nickname, m.Address, state, strings.Join(tags, ", "))
		}
	}
	_ = w.Flush()
	return 0
}

// parseCreateRoom takes the name's words and -max in any order, as people type them.
func parseCreateRoom(args []string) (name string, maxMembers int, err error) {
	fs := flag.NewFlagSet("rooms create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	max := fs.Int("max", 0, "quantas pessoas cabem (o padrão vem do servidor)")
	var words []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return "", 0, err
		}
		if fs.NArg() == 0 {
			break
		}
		words, args = append(words, fs.Arg(0)), fs.Args()[1:]
	}
	name = strings.TrimSpace(strings.Join(words, " "))
	if name == "" {
		return "", 0, errors.New("missing room name")
	}
	return name, *max, nil
}

func createRoom(ctx context.Context, api *apiclient.Client, args []string) int {
	name, maxMembers, err := parseCreateRoom(args)
	if err != nil {
		fmt.Fprint(os.Stderr, roomsUsage)
		return 2
	}
	room, err := api.CreateRoom(ctx, apiclient.CreateRoom{Name: name, MaxMembers: maxMembers})
	if err != nil {
		return fail(err)
	}
	fmt.Printf("Sala %s criada. Mande o código %s para quem você quer chamar.\n", room.Name, room.Code)
	refreshRooms()
	return 0
}

func leaveRoom(ctx context.Context, api *apiclient.Client, which string) int {
	list, err := api.Rooms(ctx)
	if err != nil {
		return fail(err)
	}
	for _, room := range list {
		if room.ID == which || strings.EqualFold(room.Code, which) || strings.EqualFold(room.Name, which) {
			if err := api.LeaveRoom(ctx, room.ID); err != nil {
				return fail(err)
			}
			fmt.Printf("Você saiu de %s.\n", room.Name)
			refreshRooms()
			return 0
		}
	}
	fmt.Fprintf(os.Stderr, "Você não está em nenhuma sala chamada %q.\n", which)
	return 1
}

// refreshRooms tells a running interface about a room change made here at
// once, rather than when the server's event arrives.
func refreshRooms() {
	if conn, err := dialService(); err == nil {
		_ = conn.Send(control.Request{Op: control.OpRoomsRefresh})
		_ = conn.Close()
	}
}

// roomsUp hands the session to the service, which keeps the interface up; with
// no service, it holds the interface itself until interrupted.
func roomsUp(ctx context.Context, sess apiclient.Session) int {
	req := control.AccountSession{Server: sess.Server, Session: sess.Token, Label: apiclient.DeviceName()}
	conn, err := dialService()
	if err != nil {
		return roomsForeground(ctx, req)
	}
	defer conn.Close()
	if err := conn.Send(control.Request{Op: control.OpRoomsUp, Rooms: &req}); err != nil {
		return fail(err)
	}
	timeout := time.After(30 * time.Second)
	events := make(chan control.RoomsStatus)
	go func() {
		for {
			var ev control.Event
			if conn.Receive(&ev) != nil {
				close(events)
				return
			}
			if ev.Rooms != nil {
				events <- *ev.Rooms
			}
		}
	}()
	// The service first replays the last run's status; this request's run starts at Connecting.
	started := false
	for {
		select {
		case st, ok := <-events:
			if !ok {
				fmt.Fprintln(os.Stderr, "O serviço fechou a conexão.")
				return 1
			}
			if st.State == roomsupervisor.StateConnecting {
				started = true
			}
			if !started {
				continue
			}
			switch st.State {
			case roomsupervisor.StateConnected:
				printConnected(st.Addresses)
				return 0
			case roomsupervisor.StateSignedOut:
				apiclient.ForgetSession()
				fmt.Fprintln(os.Stderr, st.LastError)
				return 1
			case roomsupervisor.StateUnavailable:
				fmt.Fprintln(os.Stderr, st.LastError)
				return 1
			case roomsupervisor.StateRetrying:
				fmt.Fprintf(os.Stderr, "Ainda não conectou (%s); o serviço segue tentando.\n", st.LastError)
			}
		case <-timeout:
			fmt.Fprintln(os.Stderr, "A rede das salas ainda não subiu; o serviço segue tentando. Veja com: shade rooms")
			return 1
		case <-ctx.Done():
			return 1
		}
	}
}

func roomsDown() int {
	conn, err := dialService()
	if err != nil {
		fmt.Println("A rede das salas não está ligada pelo serviço.")
		return 0
	}
	defer conn.Close()
	if err := conn.Send(control.Request{Op: control.OpRoomsDown}); err != nil {
		return fail(err)
	}
	fmt.Println("Rede das salas desligada.")
	return 0
}

func roomsForeground(ctx context.Context, req control.AccountSession) int {
	if !canHoldInterface() {
		fmt.Fprintln(os.Stderr, "Para ligar a rede das salas, instale o serviço (install.sh) ou rode como administrador.")
		return 1
	}
	sup := roomsupervisor.New(roomsupervisor.Options{
		API:   &apiclient.Client{Server: req.Server, Session: req.Session},
		Label: req.Label,
	})
	go func() {
		for st := range sup.Updates() {
			switch st.State {
			case roomsupervisor.StateConnected:
				printConnected(control.RoomsStatusFrom(st).Addresses)
				fmt.Println("Ctrl+C desliga.")
			case roomsupervisor.StateRetrying:
				fmt.Fprintf(os.Stderr, "Caiu (%s); tentando de novo…\n", errtext.Translate(st.LastError))
			}
		}
	}()
	if err := sup.Run(ctx); err != nil {
		return fail(err)
	}
	return 0
}

func printConnected(addresses []string) {
	if len(addresses) == 0 {
		fmt.Println("Rede das salas ligada. Você ainda não está em nenhuma sala.")
		return
	}
	fmt.Printf("Rede das salas ligada. Seus endereços: %s\n", strings.Join(addresses, ", "))
}

// roomsStatus reads the state the service replays to every new client.
func roomsStatus() int {
	conn, err := dialService()
	if err != nil {
		fmt.Println("A rede das salas está desligada.")
		return 0
	}
	defer conn.Close()
	found := make(chan control.RoomsStatus, 1)
	go func() {
		for {
			var ev control.Event
			if conn.Receive(&ev) != nil {
				return
			}
			if ev.Rooms != nil {
				found <- *ev.Rooms
				return
			}
		}
	}()
	select {
	case st := <-found:
		switch st.State {
		case roomsupervisor.StateConnected:
			printConnected(st.Addresses)
			fmt.Printf("Conexão direta com %d membro(s); o resto passa pelo servidor.\n", len(st.Direct))
		case roomsupervisor.StateConnecting, roomsupervisor.StateRetrying:
			fmt.Println("A rede das salas está conectando.", st.LastError)
		default:
			fmt.Println("A rede das salas está desligada.", st.LastError)
		}
	case <-time.After(2 * time.Second):
		fmt.Println("A rede das salas está desligada.")
	}
	return 0
}
