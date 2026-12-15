package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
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

// stdin is where receive reads the person's answer; tests replace it.
var stdin io.Reader = os.Stdin

func runSend(args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprint(os.Stderr, sendUsage)
		return 2
	}
	bundle, err := transfer.Collect(args)
	if err != nil {
		return fail(err)
	}
	return withFlow(func(ctx context.Context, flow *transferflow.Flow) error {
		offer, err := flow.Offer(ctx, bundle)
		if err != nil {
			return err
		}
		fmt.Printf("Código: %s. Passe para quem vai receber %s (%s)%s.\n",
			offer.Code, fileCount(offer.Files), ui.FormatVolume(uint64(offer.Bytes)), validFor(offer.ExpiresAt, time.Now()))
		var peer string
		flow.Events.Claimed = func(t apiclient.Transfer) {
			peer = t.PeerNickname
			fmt.Printf("%s usou o código. Esperando aceitar…\n", peer)
		}
		flow.Events.Connecting = func() { fmt.Println("Aceito. Conectando direto com o outro PC…") }
		flow.Events.Connected = func() { fmt.Println("Conectado direto. Enviando…") }
		flow.Events.Progress = progressPrinter(os.Stdout)
		if err := flow.Send(ctx, offer, bundle); err != nil {
			return err
		}
		sent := "enviados"
		if bundle.Files() == 1 {
			sent = "enviado"
		}
		fmt.Printf("Pronto: %s %s para %s.\n", fileCount(bundle.Files()), sent, peer)
		return nil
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
		*dir = transferflow.SaveDir(home)
	}

	return withFlow(func(ctx context.Context, flow *transferflow.Flow) error {
		offer, err := flow.Claim(ctx, fs.Arg(0))
		if err != nil {
			return err
		}
		fmt.Printf("%s quer te mandar %s (%s).\n", offer.PeerNickname, fileCount(offer.Files), ui.FormatVolume(uint64(offer.Bytes)))
		if !*yes {
			accepted, err := confirmOffer(ctx, flow, offer.ID)
			var ended offerEnded
			if errors.As(err, &ended) {
				return ended.error
			}
			if err != nil || !accepted {
				// The claim spent the code: decline even after Ctrl+C, so the sender hears now.
				declineCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer cancel()
				if declineErr := flow.Decline(declineCtx, offer.ID); err == nil {
					err = declineErr
				}
				if err == nil {
					fmt.Println("Você recusou.")
				}
				return err
			}
		}
		if err := os.MkdirAll(*dir, 0o755); err != nil {
			return err
		}
		flow.Events.Connecting = func() { fmt.Println("Conectando direto com o outro PC…") }
		flow.Events.Connected = func() { fmt.Println("Conectado direto. Recebendo…") }
		flow.Events.Progress = progressPrinter(os.Stdout)
		saved, err := flow.Receive(ctx, offer.ID, *dir)
		if err != nil {
			return err
		}
		fmt.Printf("Pronto: salvo em %s\n", *dir)
		for _, path := range saved {
			fmt.Println("  " + filepath.Base(path))
		}
		return nil
	})
}

// withFlow runs fn with a flow on the saved account and on the service's room interface,
// which must already be up.
func withFlow(fn func(context.Context, *transferflow.Flow) error) int {
	sess, ok := session()
	if !ok {
		return 1
	}
	conn, err := dialService()
	if err != nil {
		return fail(errRoomsOff)
	}
	defer conn.Close()

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	pairs := transferflow.NewServicePairs(func(r control.Request) error { return conn.Send(r) })
	first := make(chan control.RoomsStatus, 1)
	go func() {
		seen := false
		for {
			var ev control.Event
			if conn.Receive(&ev) != nil {
				// The service drops the pair with the connection: the transfer can't go on.
				cancel(transferflow.ErrServiceGone)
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

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = fn(ctx, &transferflow.Flow{API: sess.Client(), Pairs: pairs})
	switch {
	case err == nil:
		return 0
	case errors.Is(context.Cause(ctx), transferflow.ErrServiceGone):
		return fail(transferflow.ErrServiceGone)
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(os.Stderr, "Transferência cancelada.")
		return 1
	}
	return fail(err)
}

// validFor says how long the code lasts, from the server's expiry.
func validFor(expiresAt string, now time.Time) string {
	at, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil || !at.After(now) {
		return ""
	}
	minutes := int(math.Ceil(at.Sub(now).Minutes()))
	if minutes == 1 {
		return "; vale por 1 minuto"
	}
	return fmt.Sprintf("; vale por %d minutos", minutes)
}

func fileCount(n int) string {
	if n == 1 {
		return "1 arquivo"
	}
	return fmt.Sprintf("%d arquivos", n)
}

// offerEnded is why the server ended an offer while the person was asked about it.
type offerEnded struct{ error }

// confirmOffer asks whether to accept the claimed offer, and stops asking with offerEnded as
// soon as the server ends it, such as when the sender cancels.
func confirmOffer(ctx context.Context, flow *transferflow.Flow, id string) (bool, error) {
	watchCtx, stopWatch := context.WithCancel(ctx)
	askCtx, stopAsking := context.WithCancelCause(ctx)
	defer stopAsking(nil)
	go func() {
		if err := flow.WatchOffer(watchCtx, id); err != nil && watchCtx.Err() == nil {
			stopAsking(offerEnded{err})
		}
	}()
	accepted, err := confirm(askCtx, "Aceitar? [s/N] ")
	stopWatch()
	var ended offerEnded
	if cause := context.Cause(askCtx); errors.As(cause, &ended) {
		return false, ended
	}
	return accepted, err
}

// confirm asks a yes or no question; Ctrl+C ends the wait with ctx's error.
func confirm(ctx context.Context, label string) (bool, error) {
	answer := make(chan string, 1)
	go func() { answer <- strings.ToLower(prompt(bufio.NewReader(stdin), label)) }()
	select {
	case a := <-answer:
		return a == "s" || a == "sim", nil
	case <-ctx.Done():
		fmt.Println()
		return false, ctx.Err()
	}
}

// progressPrinter prints each file as it starts, and how far the whole has gone at most once
// a second and at the end.
func progressPrinter(w io.Writer) func(transfer.Progress) {
	var last time.Time
	file := 0
	return func(p transfer.Progress) {
		if p.File != file {
			file = p.File
			fmt.Fprintf(w, "  [%d/%d] %s (%s)\n", p.File, p.Files, p.Path, ui.FormatVolume(uint64(p.FileSize)))
		}
		if p.Done < p.Total && time.Since(last) < time.Second {
			return
		}
		last = time.Now()
		percent := 100
		if p.Total > 0 {
			percent = int(p.Done * 100 / p.Total)
		}
		fmt.Fprintf(w, "  %3d%%  %s de %s\n", percent, ui.FormatVolume(uint64(p.Done)), ui.FormatVolume(uint64(p.Total)))
	}
}
