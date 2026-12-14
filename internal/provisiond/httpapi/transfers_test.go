package httpapi

import (
	"bufio"
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/transfers"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard/wireguardtest"
)

// transferWorld is a server with rooms and transfers, and accounts that can sign in.
type transferWorld struct {
	*accountServer
	wg1 *wireguardtest.Fake
}

func newTransferWorld(t *testing.T) *transferWorld {
	t.Helper()
	as := newAccountServer(t)
	wg1 := as.withRooms()
	as.transfers = transfers.New(transfers.Options{Connections: as.roomConns, Broker: as.roomEvents, Now: as.clock.now, Random: rand.Reader})
	return &transferWorld{accountServer: as, wg1: wg1}
}

// signIn creates an account and returns its session.
func (w *transferWorld) signIn(t *testing.T, nickname string) string {
	t.Helper()
	email := nickname + "@exemplo.com"
	w.store.AddAccount(account.Account{Email: email, Nickname: nickname})
	return w.sessionFor(t, email)
}

// connect puts the account's room connection on wg1, with direct connections on, and the
// public endpoint wg1 hears it from.
func (w *transferWorld) connect(t *testing.T, session string, key byte, endpoint string) {
	t.Helper()
	rec := w.serve(w.authed(t, http.MethodPost, "/v2/rooms/connection", session, roomConnectRequest{
		PubKey: testPublicKey(key), P2P: true, LANEndpoints: []string{fmt.Sprintf("192.168.0.%d:51900", key)},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("connect = %d %q", rec.Code, rec.Body.String())
	}
	if w.wg1.Stats == nil {
		w.wg1.Stats = map[string]wireguard.PeerStat{}
	}
	w.wg1.Stats[testPublicKey(key)] = wireguard.PeerStat{Endpoint: endpoint}
	w.roomConns.UpdateEndpoints()
}

func (w *transferWorld) call(t *testing.T, method, path, session string, body any) (int, transferJSON) {
	t.Helper()
	rec := w.serve(w.authed(t, method, path, session, body))
	if rec.Code != http.StatusOK {
		return rec.Code, transferJSON{}
	}
	return rec.Code, decode[transferJSON](t, rec.Body.Bytes())
}

func (w *transferWorld) offer(t *testing.T, session string) transferJSON {
	t.Helper()
	code, tr := w.call(t, http.MethodPost, "/v2/transfers", session, createTransferRequest{Files: 3, Bytes: 1 << 30})
	if code != http.StatusOK {
		t.Fatalf("create = %d", code)
	}
	return tr
}

func (w *transferWorld) claim(t *testing.T, session, code string) (int, transferJSON) {
	t.Helper()
	return w.call(t, http.MethodPost, "/v2/transfers/claim", session, claimTransferRequest{Code: code})
}

// otherCode is a code that is not the given one.
func otherCode(t *testing.T, code string, n int) string {
	t.Helper()
	c, err := strconv.Atoi(code)
	if err != nil {
		t.Fatalf("code %q is not a number", code)
	}
	return fmt.Sprintf("%04d", (c+n)%10000)
}

func TestTransferFromOfferToPairing(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	lucas := w.signIn(t, "lucas")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	w.connect(t, lucas, 2, "198.51.100.2:40002")

	offer := w.offer(t, otavio)
	if len(offer.Code) != 4 || strings.Trim(offer.Code, "0123456789") != "" {
		t.Errorf("code = %q, want 4 digits", offer.Code)
	}
	if offer.State != "open" || offer.Role != "sender" || offer.Files != 3 || offer.Bytes != 1<<30 || offer.Pairing != nil {
		t.Errorf("offer = %+v", offer)
	}
	if want := w.clock.now().Add(10 * time.Minute).UTC().Format(time.RFC3339); offer.ExpiresAt != want {
		t.Errorf("expires_at = %s, want %s", offer.ExpiresAt, want)
	}

	status, claimed := w.claim(t, lucas, offer.Code)
	if status != http.StatusOK || claimed.ID != offer.ID || claimed.State != "claimed" || claimed.Role != "receiver" ||
		claimed.PeerNickname != "otavio" || claimed.Files != 3 || claimed.Bytes != 1<<30 || claimed.Code != "" {
		t.Fatalf("claim = %d %+v", status, claimed)
	}

	rec := w.serve(w.authed(t, http.MethodGet, "/v2/transfers", otavio, nil))
	list := decode[transfersResponse](t, rec.Body.Bytes())
	if len(list.Transfers) != 1 || list.Transfers[0].State != "claimed" || list.Transfers[0].PeerNickname != "lucas" || list.Transfers[0].Code != "" {
		t.Errorf("sender's list after the claim = %+v", list)
	}

	status, accepted := w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/accept", lucas, nil)
	if status != http.StatusOK || accepted.State != "accepted" || accepted.Pairing == nil {
		t.Fatalf("accept = %d %+v", status, accepted)
	}
	got := *accepted.Pairing
	if got.PubKey != testPublicKey(1) || got.Endpoint != "198.51.100.1:40001" || len(got.LANEndpoints) != 1 || got.LANEndpoints[0] != "192.168.0.1:51900" {
		t.Errorf("receiver's pairing = %+v", got)
	}

	_, sender := w.call(t, http.MethodGet, "/v2/transfers/"+offer.ID, otavio, nil)
	if sender.Pairing == nil {
		t.Fatalf("sender sees no pairing: %+v", sender)
	}
	mine := *sender.Pairing
	if mine.PubKey != testPublicKey(2) || mine.Endpoint != "198.51.100.2:40002" || mine.Secret != got.Secret || len(mine.Secret) < 40 {
		t.Errorf("sender's pairing = %+v", mine)
	}
	if mine.Address != got.PeerAddress || mine.PeerAddress != got.Address || mine.Address == mine.PeerAddress {
		t.Errorf("addresses don't mirror: sender %+v, receiver %+v", mine, got)
	}
	pairs := netip.MustParsePrefix("10.20.0.0/24")
	for _, a := range []string{mine.Address, mine.PeerAddress} {
		if addr, err := netip.ParseAddr(a); err != nil || !pairs.Contains(addr) || addr == pairs.Addr() {
			t.Errorf("pair address %q is not a host of %s", a, pairs)
		}
		if a == "10.20.0.1" {
			t.Errorf("pair address %s is the server's own address on wg1", a)
		}
	}

	if status, done := w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/close", otavio, closeTransferRequest{Outcome: "done"}); status != http.StatusOK || done.State != "done" || done.Pairing != nil {
		t.Errorf("close = %d %+v", status, done)
	}
	if _, seen := w.call(t, http.MethodGet, "/v2/transfers/"+offer.ID, lucas, nil); seen.State != "done" {
		t.Errorf("receiver sees %q after the close, want done", seen.State)
	}
	if status, _ := w.claim(t, w.signIn(t, "bia"), offer.Code); status != http.StatusNotFound {
		t.Errorf("claiming a used code = %d, want 404", status)
	}
}

func TestTransferCodeIsSingleUse(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	offer := w.offer(t, otavio)

	if status, _ := w.claim(t, w.signIn(t, "lucas"), offer.Code); status != http.StatusOK {
		t.Fatalf("first claim = %d", status)
	}
	if status, _ := w.claim(t, w.signIn(t, "bia"), offer.Code); status != http.StatusNotFound {
		t.Errorf("second claim = %d, want 404", status)
	}
}

func TestTransferCodeExpiresInTenMinutes(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	lucas := w.signIn(t, "lucas")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	offer := w.offer(t, otavio)

	w.clock.advance(10*time.Minute + time.Second)
	if status, _ := w.claim(t, lucas, offer.Code); status != http.StatusNotFound {
		t.Errorf("claim after 10 minutes = %d, want 404", status)
	}
	if _, seen := w.call(t, http.MethodGet, "/v2/transfers/"+offer.ID, otavio, nil); seen.State != "expired" || seen.Code != "" {
		t.Errorf("sender sees %+v, want expired without the code", seen)
	}
}

func TestTransferAccountGetsFiveWrongCodesAnHour(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	lucas := w.signIn(t, "lucas")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	offer := w.offer(t, otavio)

	for i := 1; i <= 5; i++ {
		if status, _ := w.claim(t, lucas, otherCode(t, offer.Code, i)); status != http.StatusNotFound {
			t.Fatalf("wrong code %d = %d, want 404", i, status)
		}
	}
	if status, _ := w.claim(t, lucas, offer.Code); status != http.StatusTooManyRequests {
		t.Errorf("right code after 5 wrong ones = %d, want 429", status)
	}

	w.clock.advance(time.Hour)
	offer = w.offer(t, otavio)
	if status, _ := w.claim(t, lucas, offer.Code); status != http.StatusOK {
		t.Errorf("right code an hour later = %d, want 200", status)
	}
}

func TestTransferCodeIsVoidedAfterTwentyWrongTriesFromAnyone(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	offer := w.offer(t, otavio)

	n := 0
	for a := range 4 {
		guesser := w.signIn(t, fmt.Sprintf("guess%d", a))
		for range 5 {
			n++
			w.claim(t, guesser, otherCode(t, offer.Code, n))
		}
	}
	if _, seen := w.call(t, http.MethodGet, "/v2/transfers/"+offer.ID, otavio, nil); seen.State != "voided" {
		t.Errorf("after 20 wrong tries the sender sees %q, want voided", seen.State)
	}
	if status, _ := w.claim(t, w.signIn(t, "lucas"), offer.Code); status != http.StatusNotFound {
		t.Errorf("the voided code = %d, want 404", status)
	}
}

func TestTransferOffersAreLimitedToThreePerAccount(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	var offers []transferJSON
	for range 3 {
		offers = append(offers, w.offer(t, otavio))
	}
	if offers[0].Code == offers[1].Code || offers[1].Code == offers[2].Code || offers[0].Code == offers[2].Code {
		t.Errorf("open offers share a code: %s %s %s", offers[0].Code, offers[1].Code, offers[2].Code)
	}
	if status, _ := w.call(t, http.MethodPost, "/v2/transfers", otavio, createTransferRequest{Files: 1, Bytes: 1}); status != http.StatusTooManyRequests {
		t.Errorf("fourth offer = %d, want 429", status)
	}
	w.call(t, http.MethodPost, "/v2/transfers/"+offers[0].ID+"/close", otavio, closeTransferRequest{Outcome: "cancelled"})
	if status, _ := w.call(t, http.MethodPost, "/v2/transfers", otavio, createTransferRequest{Files: 1, Bytes: 1}); status != http.StatusOK {
		t.Errorf("offer after cancelling one = %d, want 200", status)
	}
}

func TestTransferRefusals(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	lucas := w.signIn(t, "lucas")
	bia := w.signIn(t, "bia")

	if status, _ := w.call(t, http.MethodPost, "/v2/transfers", otavio, createTransferRequest{Files: 1, Bytes: 1}); status != http.StatusConflict {
		t.Errorf("offer without a room connection = %d, want 409", status)
	}
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	if status, _ := w.call(t, http.MethodPost, "/v2/transfers", otavio, createTransferRequest{Files: 0, Bytes: 1}); status != http.StatusBadRequest {
		t.Errorf("offer with no files = %d, want 400", status)
	}
	offer := w.offer(t, otavio)
	if status, _ := w.claim(t, otavio, offer.Code); status != http.StatusConflict {
		t.Errorf("claiming one's own code = %d, want 409", status)
	}
	if status, _ := w.claim(t, lucas, offer.Code); status != http.StatusOK {
		t.Fatalf("claim = %d", status)
	}
	if status, _ := w.call(t, http.MethodGet, "/v2/transfers/"+offer.ID, bia, nil); status != http.StatusNotFound {
		t.Errorf("a third account reading = %d, want 404", status)
	}
	if status, _ := w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/accept", bia, nil); status != http.StatusNotFound {
		t.Errorf("a third account accepting = %d, want 404", status)
	}
	if status, _ := w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/accept", otavio, nil); status != http.StatusNotFound {
		t.Errorf("the sender accepting = %d, want 404", status)
	}
	if status, _ := w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/accept", lucas, nil); status != http.StatusConflict {
		t.Errorf("accepting without a room connection = %d, want 409", status)
	}
	w.connect(t, lucas, 2, "198.51.100.2:40002")
	if status, _ := w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/close", lucas, closeTransferRequest{Outcome: "cancelled"}); status != http.StatusOK {
		t.Errorf("declining = %d", status)
	}
	if status, _ := w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/accept", lucas, nil); status != http.StatusConflict {
		t.Errorf("accepting a cancelled transfer = %d, want 409", status)
	}
}

func TestTransferPairAddressesDontRepeatForAnAccount(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	seen := map[string]bool{}
	for i := range 3 {
		receiver := w.signIn(t, fmt.Sprintf("r%d", i))
		w.connect(t, receiver, byte(10+i), fmt.Sprintf("198.51.100.%d:40000", 10+i))
		offer := w.offer(t, otavio)
		w.claim(t, receiver, offer.Code)
		_, tr := w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/accept", receiver, nil)
		if tr.Pairing == nil {
			t.Fatalf("accept %d gave no pairing", i)
		}
		for _, a := range []string{tr.Pairing.Address, tr.Pairing.PeerAddress} {
			if seen[a] {
				t.Errorf("pair address %s handed out twice to otavio's open transfers", a)
			}
			seen[a] = true
		}
	}
}

func TestAcceptedTransferExpiresWhenNobodyReadsIt(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	lucas := w.signIn(t, "lucas")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	w.connect(t, lucas, 2, "198.51.100.2:40002")
	offer := w.offer(t, otavio)
	w.claim(t, lucas, offer.Code)
	w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/accept", lucas, nil)

	// A transfer longer than the code's 10 minutes stays while the apps keep reading it.
	for range 15 {
		w.clock.advance(time.Minute)
		if _, tr := w.call(t, http.MethodGet, "/v2/transfers/"+offer.ID, otavio, nil); tr.State != "accepted" {
			t.Fatalf("a transfer still read = %q, want accepted", tr.State)
		}
	}
	w.clock.advance(3*time.Minute + time.Second)
	if _, tr := w.call(t, http.MethodGet, "/v2/transfers/"+offer.ID, lucas, nil); tr.State != "expired" {
		t.Errorf("a transfer nobody read for 3 minutes = %q, want expired", tr.State)
	}
}

// eventStream follows an account's /v2/events and returns the next event's name.
func (w *transferWorld) eventStream(t *testing.T, session string) func() string {
	t.Helper()
	srv := httptest.NewServer(w.routes())
	t.Cleanup(srv.Close)
	// A missing event fails the read instead of hanging the test.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v2/events", nil)
	req.Header.Set("Authorization", "Bearer "+session)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	events := bufio.NewReader(resp.Body)
	next := func() string {
		t.Helper()
		for {
			line, err := events.ReadString('\n')
			if err != nil {
				t.Fatalf("reading the stream: %v", err)
			}
			if name, ok := strings.CutPrefix(strings.TrimRight(line, "\n"), "event: "); ok {
				return name
			}
		}
	}
	if name := next(); name != "peers" {
		t.Fatalf("first event = %s", name)
	}
	return next
}

func TestTransferEventsReachBothSides(t *testing.T) {
	w := newTransferWorld(t)
	otavio := w.signIn(t, "otavio")
	lucas := w.signIn(t, "lucas")
	w.connect(t, otavio, 1, "198.51.100.1:40001")
	w.connect(t, lucas, 2, "198.51.100.2:40002")
	sender := w.eventStream(t, otavio)
	receiver := w.eventStream(t, lucas)

	offer := w.offer(t, otavio)
	w.claim(t, lucas, offer.Code)
	if name := sender(); name != "transfers" {
		t.Errorf("after the claim the sender got %s, want transfers", name)
	}
	w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/accept", lucas, nil)
	if name := sender(); name != "transfers" {
		t.Errorf("after the accept the sender got %s, want transfers", name)
	}
	w.call(t, http.MethodPost, "/v2/transfers/"+offer.ID+"/close", otavio, closeTransferRequest{Outcome: "cancelled"})
	if name := receiver(); name != "transfers" {
		t.Errorf("after the sender cancelled the receiver got %s, want transfers", name)
	}

	// An offer that expires is found by whichever request comes next; its sender still hears of it.
	offer = w.offer(t, otavio)
	sender() // the close above
	w.clock.advance(transfers.CodeTTL)
	w.call(t, http.MethodGet, "/v2/transfers", lucas, nil)
	if name := sender(); name != "transfers" {
		t.Errorf("after the offer expired the sender got %s, want transfers", name)
	}

	offer = w.offer(t, otavio)
	for i := range 4 {
		guesser := w.signIn(t, fmt.Sprintf("guess%d", i))
		for n := range 5 {
			w.claim(t, guesser, otherCode(t, offer.Code, 1+i*5+n))
		}
	}
	if name := sender(); name != "transfers" {
		t.Errorf("after the offer was voided the sender got %s, want transfers", name)
	}
}

func TestTransferRoutesWithoutRooms(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")
	if rec := as.serve(as.authed(t, http.MethodGet, "/v2/transfers", token, nil)); rec.Code != http.StatusNotFound {
		t.Errorf("transfers without wg1 = %d, want 404", rec.Code)
	}
}

func TestTransferContractFixtures(t *testing.T) {
	t.Run("create", func(t *testing.T) { contracttest.AssertRoundTrip[createTransferRequest](t, "transfer-create.json") })
	t.Run("claim", func(t *testing.T) { contracttest.AssertRoundTrip[claimTransferRequest](t, "transfer-claim.json") })
	t.Run("close", func(t *testing.T) { contracttest.AssertRoundTrip[closeTransferRequest](t, "transfer-close.json") })
	t.Run("transfer", func(t *testing.T) { contracttest.AssertRoundTrip[transferJSON](t, "transfer.json") })
	t.Run("list", func(t *testing.T) { contracttest.AssertRoundTrip[transfersResponse](t, "transfers.json") })
}
