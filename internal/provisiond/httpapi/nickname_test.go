package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
)

func TestChangingTheNickname(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.store.AddAccount(account.Account{Email: "otavio@exemplo.com", Nickname: "otavio"})
	lucasAccount := as.store.AddAccount(account.Account{Email: "lucas@exemplo.com", Nickname: "lucas"})
	otavio := as.sessionFor(t, "otavio@exemplo.com")
	lucas := as.sessionFor(t, "lucas@exemplo.com")
	room := decode[roomJSON](t, as.serve(as.authed(t, http.MethodPost, "/v2/rooms", otavio, createRoomRequest{Name: "Sexta"})).Body.Bytes())
	as.serve(as.authed(t, http.MethodPost, "/v2/rooms/join", lucas, joinRoomRequest{Code: room.Code}))
	events, unsubscribe := as.roomEvents.Subscribe(room.OwnerID)
	defer unsubscribe()
	own, unsubscribeOwn := as.roomEvents.Subscribe(lucasAccount.ID)
	defer unsubscribeOwn()

	patch := func(token, nickname string) (int, string, accountJSON) {
		t.Helper()
		rec := as.serve(as.authed(t, http.MethodPatch, "/v2/me", token, accountUpdateRequest{Nickname: nickname}))
		if rec.Code != http.StatusOK {
			return rec.Code, rec.Body.String(), accountJSON{}
		}
		return rec.Code, "", decode[accountJSON](t, rec.Body.Bytes())
	}

	for nickname, want := range map[string]struct {
		status int
		text   string
	}{
		"x":      {http.StatusBadRequest, "de 2 a 24 caracteres"},
		"!!":     {http.StatusBadRequest, "pelo menos uma letra"},
		"Otávio": {http.StatusConflict, "escolha outro"},
	} {
		if status, text, _ := patch(lucas, nickname); status != want.status || !strings.Contains(text, want.text) {
			t.Errorf("PATCH %q = %d %q, want %d %q", nickname, status, text, want.status, want.text)
		}
	}
	if got := events.Take(); got != 0 {
		t.Errorf("refused nicknames signaled %b", got)
	}

	if status, text, a := patch(lucas, " Luke "); status != http.StatusOK || a.Nickname != "Luke" || a.ID != lucasAccount.ID {
		t.Fatalf("PATCH = %d %q %+v", status, text, a)
	}
	if got := events.Take(); got != rooms.SignalRooms {
		t.Errorf("the room-mate's signals = %b, want rooms", got)
	}
	if got := own.Take(); got != rooms.SignalAccount|rooms.SignalRooms {
		t.Errorf("the account's own signals = %b, want account and rooms", got)
	}
	if me := decode[accountJSON](t, as.serve(as.authed(t, http.MethodGet, "/v2/me", lucas, nil)).Body.Bytes()); me.Nickname != "Luke" {
		t.Errorf("/v2/me = %+v", me)
	}
	list := decode[roomsResponse](t, as.serve(as.authed(t, http.MethodGet, "/v2/rooms", otavio, nil)).Body.Bytes())
	if m := list.Rooms[0].Members[1]; m.Nickname != "Luke" || m.NameTaken {
		t.Errorf("member = %+v", m)
	}
}

// Whoever shares no room yet may share one later, or have a friend in common in two.
func TestANicknameBelongsToOneAccount(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.store.AddAccount(account.Account{Email: "rafa@exemplo.com", Nickname: "Rafa"})
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	token := as.sessionFor(t, "bia@exemplo.com")
	for nickname, want := range map[string]int{"ráfa": http.StatusConflict, "Bia": http.StatusOK} {
		if rec := as.serve(as.authed(t, http.MethodPatch, "/v2/me", token, accountUpdateRequest{Nickname: nickname})); rec.Code != want {
			t.Errorf("PATCH %q = %d %q, want %d", nickname, rec.Code, rec.Body.String(), want)
		}
	}

	as.store.AddInvite(accounttest.Invite{Key: testKey})
	started := decode[loginResponse](t, as.post(t, "/v2/auth/login", loginRequest{Email: "novo@exemplo.com", AccessKey: testKey, Nickname: "rafa"}).Body.Bytes())
	as.post(t, "/v2/auth/confirm", linkRequest{Token: as.lastLink(t)})
	got := decode[pollResponse](t, as.post(t, "/v2/auth/poll", pollRequest{RequestID: started.RequestID, PollSecret: started.PollSecret}).Body.Bytes())
	if got.Account == nil || got.Account.Nickname != "" {
		t.Errorf("signed up with a taken nickname as %+v, want an account still to choose one", got.Account)
	}
}

func TestChangingTheNicknameWithoutRooms(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	token := as.sessionFor(t, "bia@exemplo.com")
	rec := as.serve(as.authed(t, http.MethodPatch, "/v2/me", token, accountUpdateRequest{Nickname: "Bia Souza"}))
	if a := decode[accountJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || a.Nickname != "Bia Souza" {
		t.Errorf("PATCH /v2/me = %d %+v", rec.Code, a)
	}
	if rec := as.serve(as.authed(t, http.MethodPatch, "/v2/me", "gvs_no", accountUpdateRequest{Nickname: "x"})); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session = %d, want 401", rec.Code)
	}
}

func TestANicknameThatFailedHalfwayCanBeSavedAgain(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	token := as.sessionFor(t, "bia@exemplo.com")
	as.serve(as.authed(t, http.MethodPost, "/v2/rooms", token, createRoomRequest{Name: "Sexta"}))
	shown := func() (account, member string) {
		me := decode[accountJSON](t, as.serve(as.authed(t, http.MethodGet, "/v2/me", token, nil)).Body.Bytes())
		list := decode[roomsResponse](t, as.serve(as.authed(t, http.MethodGet, "/v2/rooms", token, nil)).Body.Bytes())
		return me.Nickname, list.Rooms[0].Members[0].Nickname
	}
	save := func() int {
		return as.serve(as.authed(t, http.MethodPatch, "/v2/me", token, accountUpdateRequest{Nickname: "Bia Souza"})).Code
	}

	shown() // caches the session, which the failing store can't look up
	as.store.Err = errors.New("no database")
	if status := save(); status != http.StatusServiceUnavailable {
		t.Errorf("PATCH with the accounts failing = %d, want 503", status)
	}
	as.store.Err = nil
	if account, _ := shown(); account != "bia" {
		t.Errorf("the account became %q, leaving nothing to save again", account)
	}
	if status := save(); status != http.StatusOK {
		t.Errorf("PATCH again = %d", status)
	}
	if account, member := shown(); account != "Bia Souza" || member != "Bia Souza" {
		t.Errorf("account %q, member %q", account, member)
	}
}

// A request authenticated before a nickname change enters the room only after it.
func TestEnteringARoomUsesTheNicknameOfNow(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	a := as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	token := as.sessionFor(t, "bia@exemplo.com")
	req := as.authed(t, http.MethodPost, "/v2/rooms", token, createRoomRequest{Name: "Sexta"})
	id, _, err := as.accounts.Authenticate(req.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := as.accounts.SetNickname(req.Context(), a, "Bia Souza"); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	as.handleCreateRoom(rec, req.WithContext(context.WithValue(req.Context(), identityKey{}, id)))
	if room := decode[roomJSON](t, rec.Body.Bytes()); room.Members[0].Nickname != "Bia Souza" {
		t.Errorf("entered as %q", room.Members[0].Nickname)
	}
}

// An account whose nickname was cleared in the database is a new one again, its rooms included.
func TestAnAccountWithoutANickname(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	bia := as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	as.store.AddAccount(account.Account{Email: "otavio@exemplo.com", Nickname: "otavio"})
	token, mate := as.sessionFor(t, "bia@exemplo.com"), as.sessionFor(t, "otavio@exemplo.com")
	create := func(token string) *httptest.ResponseRecorder {
		return as.serve(as.authed(t, http.MethodPost, "/v2/rooms", token, createRoomRequest{Name: "Sexta"}))
	}
	join := func(token, code string) *httptest.ResponseRecorder {
		return as.serve(as.authed(t, http.MethodPost, "/v2/rooms/join", token, joinRoomRequest{Code: code}))
	}
	seen := func() string {
		list := decode[roomsResponse](t, as.serve(as.authed(t, http.MethodGet, "/v2/rooms", mate, nil)).Body.Bytes())
		return list.Rooms[0].Members[0].Nickname
	}
	room := decode[roomJSON](t, create(token).Body.Bytes())
	join(mate, room.Code)
	other := decode[roomJSON](t, create(mate).Body.Bytes())

	as.store.Accounts[bia.ID].Nickname = ""
	as.accounts.InvalidateAccount(bia.ID)
	for name, rec := range map[string]*httptest.ResponseRecorder{"creating": create(token), "joining": join(token, other.Code)} {
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "escolha um apelido") {
			t.Errorf("%s a room = %d %q, want 409 asking for a nickname", name, rec.Code, rec.Body.String())
		}
	}
	if rec := join(token, room.Code); rec.Code != http.StatusOK {
		t.Errorf("joining a room it is already in = %d %q", rec.Code, rec.Body.String())
	}
	if got := seen(); got != "bia" {
		t.Errorf("room-mates see %q until it chooses, want the nickname it had", got)
	}

	if rec := as.serve(as.authed(t, http.MethodPatch, "/v2/me", token, accountUpdateRequest{Nickname: "Bia Souza"})); rec.Code != http.StatusOK {
		t.Fatalf("PATCH = %d %q", rec.Code, rec.Body.String())
	}
	if got := seen(); got != "Bia Souza" {
		t.Errorf("room-mates see %q after it chose", got)
	}
	if rec := join(token, other.Code); rec.Code != http.StatusOK {
		t.Errorf("joining with a nickname = %d %q", rec.Code, rec.Body.String())
	}
}

func TestSigningUpWithoutANickname(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddInvite(accounttest.Invite{Key: testKey})
	started := decode[loginResponse](t, as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", AccessKey: testKey}).Body.Bytes())
	as.post(t, "/v2/auth/confirm", linkRequest{Token: as.lastLink(t)})
	got := decode[pollResponse](t, as.post(t, "/v2/auth/poll", pollRequest{RequestID: started.RequestID, PollSecret: started.PollSecret}).Body.Bytes())
	if got.Status != pollApproved || got.Account == nil || got.Account.Nickname != "" {
		t.Errorf("poll = %+v, want an account without a nickname", got)
	}
}

func TestThePanelNamesAnAccountWithoutANicknameByItsEmail(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{ID: "a1", Email: "bia@exemplo.com", Nickname: "bia"})
	as.store.AddAccount(account.Account{ID: "a2", Email: "nova@exemplo.com"})
	as.admin = &fakeAdmin{accounts: as.store}
	labels, err := as.accountLabels(context.Background())
	if err != nil || labels["a1"] != "bia" || labels["a2"] != "nova@exemplo.com" {
		t.Errorf("labels = %v, %v", labels, err)
	}
}
