// Command sharesender is the app and the server of a share link in one, for the page's end-to-end
// test (site/share.e2e.mjs): it shares PATHs through the real routes and core, with an account in
// memory. It prints a JSON line for each thing that happens; a line on stdin starts another link, of
// the paths in it as a JSON array, or of the first ones when it is empty.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/httpapi"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/links"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail/mailtest"
	"github.com/bumaruf/discord-go-vpn/internal/sharelink"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: sharesender PATH...")
	}
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func say(event string, fields map[string]any) {
	line := map[string]any{"event": event}
	for k, v := range fields {
		line[k] = v
	}
	_ = json.NewEncoder(os.Stdout).Encode(line)
}

func run(first []string) error {
	ctx := context.Background()
	outbox := &mailtest.Outbox{}
	accounts := accounttest.New()
	service := account.New(account.Options{
		Store: accounts, Mail: outbox, Now: time.Now, Random: rand.Reader, AppURL: "https://panel.example",
	})
	server := httptest.NewUnstartedServer(httpapi.New(httpapi.Options{Accounts: service, Links: links.New(time.Now)}))
	server.StartTLS()
	defer server.Close()

	accounts.AddAccount(account.Account{Email: "ana@example.com", Nickname: "ana"})
	session, err := signIn(ctx, service, outbox)
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		return err
	}
	say("server", map[string]any{"port": port})

	client := server.Client()
	client.Timeout = 20 * time.Second
	stdin := bufio.NewScanner(os.Stdin)
	stdin.Buffer(nil, 16<<20) // thousands of paths go in a line
	paths := first
	for {
		linkCtx, cancel := context.WithCancel(ctx)
		over := make(chan error, 1)
		go func() {
			over <- share(linkCtx, &apiclient.Client{Server: server.URL, Session: session, HTTP: client}, paths)
		}()
		more := stdin.Scan()
		cancel()
		if err := <-over; !errors.Is(err, context.Canceled) {
			return err
		}
		if !more {
			return stdin.Err()
		}
		paths = first
		if line := stdin.Bytes(); len(line) > 0 {
			paths = nil
			if err := json.Unmarshal(line, &paths); err != nil {
				return err
			}
		}
	}
}

func share(ctx context.Context, api sharelink.API, paths []string) error {
	content, err := sharelink.Collect(paths)
	if err != nil {
		return err
	}
	link := sharelink.Link{API: api, Content: content, Events: sharelink.Events{
		Ready: func(url string, _ time.Time) {
			_, fragment, _ := strings.Cut(url, "#")
			say("ready", map[string]any{"fragment": fragment})
		},
		Opened:  func() { say("opened", nil) },
		Started: func() { say("started", nil) },
		Ended: func(r sharelink.Result) {
			say("ended", map[string]any{
				"outcome": r.Outcome, "bytes": r.Bytes, "seconds": r.Duration.Seconds(),
				"connection": r.Connection, "browser": r.Browser, "public_address": r.PublicAddress, "changed": r.Changed,
			})
		},
	}}
	return link.Run(ctx)
}

var linkToken = regexp.MustCompile(`/auth/([A-Za-z0-9_-]+)`)

func signIn(ctx context.Context, service *account.Service, outbox *mailtest.Outbox) (string, error) {
	started, err := service.StartLogin(ctx, account.LoginInput{Email: "ana@example.com"})
	if err != nil {
		return "", err
	}
	m, ok := outbox.Last()
	if !ok {
		return "", fmt.Errorf("no login email")
	}
	if err := service.Confirm(ctx, linkToken.FindStringSubmatch(m.Text)[1]); err != nil {
		return "", err
	}
	res, err := service.Poll(ctx, started.RequestID, started.PollSecret)
	return res.Token, err
}
