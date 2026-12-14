package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
	"github.com/bumaruf/discord-go-vpn/internal/transferflow"
	"github.com/bumaruf/discord-go-vpn/internal/ui"
)

const sendUsage = `Uso: shade send CAMINHO...

Manda arquivos e pastas direto para outro PC, sem passar pelo servidor. Mostra um
código de 4 dígitos para a outra pessoa usar em: shade receive CÓDIGO
`

const receiveUsage = `Uso: shade receive [-y] [-dir PASTA] CÓDIGO
`

var errRoomsOff = errors.New("a rede das salas está desligada neste PC, e a transferência passa por ela. Ligue com: shade rooms up")

func runSend(args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprint(os.Stderr, sendUsage)
		return 2
	}
	bundle, err := transfer.Collect(args)
	if err != nil {
		return fail(err)
	}
	return withFlow(func(ctx context.Context, flow *transferflow.Flow) int {
		var peer string
		flow.Events.Offered = func(t apiclient.Transfer) {
			fmt.Printf("Código: %s. Passe para quem vai receber %s (%s); vale por 10 minutos.\n",
				t.Code, files(t.Files), ui.FormatVolume(uint64(t.Bytes)))
		}
		flow.Events.Claimed = func(t apiclient.Transfer) {
			peer = t.PeerNickname
			fmt.Printf("%s usou o código. Esperando aceitar…\n", peer)
		}
		flow.Events.Connecting = func() { fmt.Println("Aceito. Conectando direto com o outro PC…") }
		flow.Events.Connected = func() { fmt.Println("Conectado direto. Enviando…") }
		flow.Events.Progress = progressPrinter()
		if err := flow.Send(ctx, bundle); err != nil {
			return fail(err)
		}
		sent := "enviados"
		if bundle.Files() == 1 {
			sent = "enviado"
		}
		fmt.Printf("Pronto: %s %s para %s.\n", files(bundle.Files()), sent, peer)
		return 0
	})
}

func runReceive(args []string) int {
	fs := flag.NewFlagSet("receive", flag.ExitOnError)
	yes := fs.Bool("y", false, "aceitar sem perguntar")
	dir := fs.String("dir", "", "onde salvar (o padrão é Downloads/Shade)")
	fs.Usage = func() { fmt.Fprint(os.Stderr, receiveUsage); fs.PrintDefaults() }
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	if *dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fail(err)
		}
		*dir = filepath.Join(home, "Downloads", "Shade")
	}

	return withFlow(func(ctx context.Context, flow *transferflow.Flow) int {
		offer, err := flow.Claim(ctx, fs.Arg(0))
		if err != nil {
			return fail(err)
		}
		fmt.Printf("%s quer te mandar %s (%s).\n", offer.PeerNickname, files(offer.Files), ui.FormatVolume(uint64(offer.Bytes)))
		if !*yes && !confirm("Aceitar? [s/N] ") {
			if err := flow.Decline(ctx, offer.ID); err != nil {
				return fail(err)
			}
			fmt.Println("Você recusou.")
			return 0
		}
		if err := os.MkdirAll(*dir, 0o755); err != nil {
			return fail(err)
		}
		flow.Events.Connecting = func() { fmt.Println("Conectando direto com o outro PC…") }
		flow.Events.Connected = func() { fmt.Println("Conectado direto. Recebendo…") }
		flow.Events.Progress = progressPrinter()
		saved, err := flow.Receive(ctx, offer.ID, *dir)
		if err != nil {
			return fail(err)
		}
		fmt.Printf("Pronto: salvo em %s\n", *dir)
		for _, path := range saved {
			fmt.Println("  " + filepath.Base(path))
		}
		return 0
	})
}

// withFlow runs fn with a flow on the saved account and on the service's room interface,
// which must already be up: a transfer never turns it on by itself.
func withFlow(fn func(context.Context, *transferflow.Flow) int) int {
	sess, ok := session()
	if !ok {
		return 1
	}
	conn, err := dialService()
	if err != nil {
		return fail(errRoomsOff)
	}
	defer conn.Close()

	pairs := transferflow.NewServicePairs(func(r control.Request) error { return conn.Send(r) })
	first := make(chan control.RoomsStatus, 1)
	go func() {
		seen := false
		for {
			var ev control.Event
			if conn.Receive(&ev) != nil {
				return
			}
			if ev.Rooms != nil {
				pairs.Update(*ev.Rooms)
				if !seen {
					seen = true
					first <- *ev.Rooms
				}
			}
		}
	}()
	// The service replays its rooms status right after its hello; none means the rooms are off.
	select {
	case st := <-first:
		if st.State != roomsupervisor.StateConnected {
			return fail(errRoomsOff)
		}
	case <-time.After(2 * time.Second):
		return fail(errRoomsOff)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return fn(ctx, &transferflow.Flow{API: sess.Client(), Pairs: pairs})
}

func files(n int) string {
	if n == 1 {
		return "1 arquivo"
	}
	return fmt.Sprintf("%d arquivos", n)
}

func confirm(label string) bool {
	answer := strings.ToLower(prompt(bufio.NewReader(os.Stdin), label))
	return answer == "s" || answer == "sim"
}

// progressPrinter prints the progress at most once a second, and at the end.
func progressPrinter() func(transfer.Progress) {
	var last time.Time
	return func(p transfer.Progress) {
		if p.Done < p.Total && time.Since(last) < time.Second {
			return
		}
		last = time.Now()
		percent := 100
		if p.Total > 0 {
			percent = int(p.Done * 100 / p.Total)
		}
		fmt.Printf("  %3d%%  %s de %s\n", percent, ui.FormatVolume(uint64(p.Done)), ui.FormatVolume(uint64(p.Total)))
	}
}
