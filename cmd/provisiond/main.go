// provisiond hands out short-lived WireGuard peer leases to clients, which renew them while
// they run, so the peer of a client that dies without releasing it expires on its own.
package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/auth"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/config"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/httpapi"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/lease"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/links"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/live"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/metrics"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/settings"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/tlscert"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

// Together they must fit in the Compose stop_grace_period, or Docker kills provisiond first.
const (
	shutdownTimeout = 10 * time.Second // for the requests in flight
	closeTimeout    = 10 * time.Second // for the queued metric writes and the database
	// fatalReportTimeout is how long a start that failed waits to tell why.
	fatalReportTimeout = 5 * time.Second
)

// errUnset is a setting provisiond can't start without.
var errUnset error = unsetError{}

type unsetError struct{}

func (unsetError) Error() string       { return "a required setting is missing" }
func (unsetError) ReportCause() string { return "unset" }

func main() {
	var (
		listen    = flag.String("listen", ":51821", "address to listen on")
		iface     = flag.String("interface", "wg0", "WireGuard interface to manage")
		endpoint  = flag.String("endpoint", "", "public tunnel address (ip:port) handed to clients")
		dns       = flag.String("dns", "1.1.1.1", "DNS server handed to clients")
		certFile  = flag.String("cert", "/etc/wireguard/provisiond.crt", "TLS certificate")
		keyFile   = flag.String("key", "/etc/wireguard/provisiond.key", "TLS certificate key")
		maxActive = flag.Int("max", 50, "maximum simultaneous leases")
		leases    = flag.String("leases", "/etc/wireguard/leases.json", "file that carries the leases across a restart")

		reportsDir = flag.String("error-reports", "/etc/wireguard/error-reports", "folder that keeps the error reports until they are sent")

		roomsIface    = flag.String("rooms-interface", "wg1", "WireGuard interface of the rooms; rooms are off when it is empty or missing")
		roomsEndpoint = flag.String("rooms-endpoint", "", "public address (ip:port) of the rooms interface")
		roomsFile     = flag.String("rooms-connections", "/etc/wireguard/rooms.json", "file that carries the room connections across a restart")
	)
	flag.Parse()

	cfg := config.Load()
	reports := errorreport.New(errorreport.Options{
		DSN: cfg.SentryDSN, Environment: cmp.Or(cfg.SentryEnvironment, "production"), Release: cmp.Or(cfg.Release, "unknown"),
		Process: "provisiond", Dir: *reportsDir,
	})
	reports.CatchCrashes()
	fatal := func(step string, err error, format string, args ...any) {
		reports.Report(errorreport.ServerStart, step, err)
		ctx, cancel := context.WithTimeout(context.Background(), fatalReportTimeout)
		reports.Flush(ctx)
		cancel()
		log.Fatalf(format, args...)
	}
	unset := func(help string) { fatal("settings", errUnset, "%s", help) }
	if cfg.MongoURI == "" {
		unset("set MONGODB_URI: the invites that authorize the clients live in the database")
	}
	if *endpoint == "" {
		unset("set -endpoint to the public tunnel address, for example 1.2.3.4:51820")
	}

	subnet, err := cfg.WGSubnetPrefix()
	if err != nil {
		fatal("settings", err, "%v", err)
	}
	legacyCutoff, err := cfg.LegacyCutoffTime()
	if err != nil {
		fatal("settings", err, "%v", err)
	}

	wg := wireguard.NewCLI(*iface)
	pub, err := wg.PublicKey()
	if err != nil {
		fatal("wireguard", err, "reading the public key of %s: %v", *iface, err)
	}

	registry := lease.NewRegistry(wg, subnet, time.Now, *maxActive)
	registry.EndInvitesAt(legacyCutoff)

	if err := tlscert.Ensure(*certFile, *keyFile); err != nil {
		fatal("certificate", err, "preparing the certificate: %v", err)
	}
	fingerprint, err := tlscert.Fingerprint(*certFile)
	if err != nil {
		fatal("certificate", err, "reading the certificate: %v", err)
	}

	// Before the reaper and the routes, so no renewal meets a registry still empty.
	restored, err := registry.Restore(*leases)
	if err != nil {
		log.Printf("restoring the leases (connected clients will reconnect): %v", err)
	}
	log.Printf("leases restored: %d", len(restored))

	go registry.Reaper()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Without the database every invite would get a 401, which makes clients discard their
	// saved token; exiting lets Compose retry while clients only see the server down.
	db, err := store.Open(ctx, cfg)
	if err != nil {
		fatal("database", err, "opening the database: %v", err)
	}
	writer := store.NewWriter(db)
	writer.ReportTo(reports)
	hub := live.NewHub()
	collector := metrics.NewCollector(wg, registry, writer, time.Now, hub.Publish)
	collector.Resume(restored)
	collector.ReportTo(reports)
	authenticator := auth.NewAuthenticator(db, time.Now)
	accounts := account.New(account.Options{
		Store:       db,
		Mail:        mail.Reported{Sender: mailSender(cfg, unset), Reports: reports},
		Now:         time.Now,
		Random:      rand.Reader,
		AppURL:      cfg.AppURL,
		AdminEmails: cfg.AdminEmails,
	})

	if cleared, err := db.ClaimRoomNames(ctx); err != nil {
		log.Printf("giving the accounts their room names: %v", err)
	} else if cleared > 0 {
		log.Printf("%d accounts had someone else's room name; the app asks them for another nickname", cleared)
	}

	limits := settings.New(adminData(db), time.Now)
	roomEvents := rooms.NewBroker()
	roomsService, roomConns, roomsPub := openRooms(db, limits, roomEvents, *roomsIface, *roomsEndpoint, *roomsFile, unset)
	background := []func(context.Context){collector.Run, reports.Run}
	saveLeases := func() error { return registry.Save(*leases) }
	if roomConns != nil {
		background = append(background, roomConns.Run)
		saveLeases = func() error {
			return errors.Join(registry.Save(*leases), roomConns.Save(*roomsFile))
		}
	}

	shareLinks := links.New(time.Now)

	log.Printf("provisiond up on %s, interface %s", *listen, *iface)
	log.Printf("certificate fingerprint (the panel's PROVISIOND_FINGERPRINT):\n  %s", fingerprint)

	srv := &http.Server{
		Addr: *listen,
		Handler: httpapi.New(httpapi.Options{
			Config:          cfg,
			Registry:        registry,
			WireGuard:       wg,
			Store:           db,
			PanelData:       db,
			Collector:       collector,
			Hub:             hub,
			Auth:            authenticator,
			Accounts:        accounts,
			LegacyCutoff:    legacyCutoff,
			Rooms:           roomsService,
			RoomConnections: roomConns,
			RoomEvents:      roomEvents,
			Links:           shareLinks,
			AdminData:       adminData(db),
			Settings:        limits,
			RoomsEndpoint:   *roomsEndpoint,
			RoomsPublicKey:  roomsPub,
			Endpoint:        *endpoint,
			DNS:             *dns,
			PublicKey:       pub,
			Reports:         reports,
		}),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		TLSConfig:    &tls.Config{MinVersion: tls.VersionTLS12},
	}
	srv.RegisterOnShutdown(hub.Close)
	srv.RegisterOnShutdown(roomEvents.Close)
	srv.RegisterOnShutdown(shareLinks.Close)
	svc := &service{
		http:            srv,
		listen:          func() error { return srv.ListenAndServeTLS(*certFile, *keyFile) },
		shutdownTimeout: shutdownTimeout,
		background:      background,
		saveLeases:      saveLeases,
		writer:          writer,
		db:              db,
	}
	if err := svc.run(ctx); err != nil {
		fatal("serve", err, "%v", err)
	}
	log.Print("provisiond stopped")
}

// openRooms wires the rooms on iface, or returns nils when it isn't set or isn't up, so a server
// without wg1 keeps serving the Discord tunnel.
func openRooms(db *store.Mongo, limits *settings.Service, events *rooms.Broker, iface, endpoint, file string, unset func(help string)) (*rooms.Service, *rooms.Connections, string) {
	if iface == "" {
		log.Print("rooms off: no -rooms-interface")
		return nil, nil, ""
	}
	wg := wireguard.NewCLI(iface)
	pub, err := wg.PublicKey()
	if err != nil {
		log.Printf("rooms off: reading the public key of %s: %v", iface, err)
		return nil, nil, ""
	}
	if endpoint == "" {
		unset("set -rooms-endpoint to the public address of the rooms interface, for example 1.2.3.4:51822")
	}
	conns := rooms.NewConnections(wg, time.Now)
	svc := rooms.New(rooms.Options{Store: db, Policy: limits.RoomPolicy, Notifier: conns, Broker: events, Now: time.Now, Random: rand.Reader})
	conns.SetSource(svc)
	conns.SetBroker(events)
	restored, err := conns.Restore(file)
	if err != nil {
		log.Printf("restoring the room connections (connected apps will reconnect): %v", err)
	}
	log.Printf("rooms on %s at %s; connections restored: %d", iface, endpoint, restored)
	return svc, conns, pub
}

// adminData keeps a nil *Mongo from becoming a non-nil interface.
func adminData(db *store.Mongo) store.AdminData {
	if db == nil {
		return nil
	}
	return db
}

// mailSender sends through Resend, or only logs the emails on a server without its key.
func mailSender(cfg config.Config, unset func(help string)) mail.Sender {
	if cfg.ResendAPIKey == "" {
		log.Print("no RESEND_API_KEY: login emails go to the log only")
		return mail.Log{}
	}
	if cfg.MailFrom == "" || cfg.AppURL == "" {
		unset("set MAIL_FROM and APP_URL: the login emails need a sender and the link's address")
	}
	return mail.Resend{APIKey: cfg.ResendAPIKey, From: cfg.MailFrom, URL: cfg.ResendURL}
}

// service is what provisiond runs once it is wired.
type service struct {
	http   *http.Server
	listen func() error
	// shutdownTimeout bounds the wait for requests in flight; the connections still open
	// after it are closed.
	shutdownTimeout time.Duration
	background      []func(context.Context) // each runs until its context ends
	saveLeases      func() error            // nil in tests that don't need it
	writer          *store.Writer           // nil without a database
	db              *store.Mongo            // nil without a database
}

// run starts the background work and serves until ctx ends or listen fails. Then it shuts
// the server down, waits for the background work, saves the leases, sends the queued writes
// and closes the database.
func (s *service) run(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	var background sync.WaitGroup
	for _, work := range s.background {
		background.Go(func() { work(ctx) })
	}

	served := make(chan error, 1)
	go func() { served <- s.listen() }()

	var err error
	select {
	case err = <-served:
		stop()
	case <-ctx.Done():
		log.Print("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
		defer cancel()
		if err := s.http.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutting down: %v; closing the connections still open", err)
			_ = s.http.Close()
		}
	}

	background.Wait()
	// No request can change the leases anymore, and saving comes before the database, whose
	// close may take its whole timeout.
	if s.saveLeases != nil {
		if err := s.saveLeases(); err != nil {
			log.Printf("saving the leases (connected clients will reconnect after the restart): %v", err)
		}
	}
	s.close()
	return err
}

func (s *service) close() {
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	if s.writer != nil {
		s.writer.Close(ctx)
	}
	s.db.Close(ctx)
}
