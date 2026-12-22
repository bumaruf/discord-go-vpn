//go:build e2e

package e2e

import (
	"net/http"
	"regexp"
	"sync"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
)

type typedLogin struct {
	RequestID         string `json:"request_id"`
	PollSecret        string `json:"poll_secret"`
	Code              string `json:"code"`
	AccessKeyRequired bool   `json:"access_key_required"`
}

func loginTyped(t *testing.T, email, key string) (login typedLogin, status int) {
	t.Helper()
	status, _ = postPublic(t, "/v2/auth/login", map[string]any{"email": email, "device_name": "e2e", "access_key": key, "typed_code": true}, &login)
	return login, status
}

func enterCode(t *testing.T, login typedLogin, code string) int {
	t.Helper()
	status, _ := postPublic(t, "/v2/auth/code", map[string]any{"request_id": login.RequestID, "poll_secret": login.PollSecret, "code": code}, nil)
	return status
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

func emailedCode(t *testing.T, email string) string {
	t.Helper()
	return codeIn(t, env.resend.waitEmail(t, email))
}

func codeIn(t *testing.T, sent resendEmail) string {
	t.Helper()
	code := sixDigits.FindString(sent.Text)
	if code == "" {
		t.Fatalf("no code in the email:\n%s", sent.Text)
	}
	return code
}

func wrongCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

// The database's side of the rules: the attempts, the single use and the people a key takes.
func TestTypedCodeAndKeyLimits(t *testing.T) {
	const email = "digita@e2e.test"
	if login, status := loginTyped(t, email, ""); status != http.StatusOK || !login.AccessKeyRequired {
		t.Fatalf("a new email = %d %+v, want the key asked for", status, login)
	}

	key := createAccessKey(t)
	spent, _ := loginTyped(t, email, key)
	code := emailedCode(t, email)
	for i, want := range []int{422, 422, 422, 422, 410} {
		if got := enterCode(t, spent, wrongCode(code)); got != want {
			t.Errorf("wrong code %d = %d, want %d", i+1, got, want)
		}
	}
	if got := enterCode(t, spent, code); got != http.StatusGone {
		t.Errorf("the right code after the last attempt = %d, want 410", got)
	}

	login, _ := loginTyped(t, email, key)
	if login.Code != "" {
		t.Errorf("the login answered its code %q", login.Code)
	}
	code = emailedCode(t, email)
	if got := enterCode(t, login, code); got != http.StatusOK {
		t.Fatalf("the right code = %d", got)
	}
	if got := enterCode(t, login, code); got != http.StatusGone {
		t.Errorf("the code again = %d, want 410", got)
	}
	if _, status := loginTyped(t, "outra@e2e.test", key); status != http.StatusGone {
		t.Errorf("a second person on an individual key = %d, want 410", status)
	}
}

// atOnce runs f n times together and counts the statuses.
func atOnce(n int, f func(i int) int) map[int]int {
	got := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { got[i] = f(i) })
	}
	wg.Wait()
	counts := map[int]int{}
	for _, status := range got {
		counts[status]++
	}
	return counts
}

func TestCodesAndSignupsSentAtOnceKeepTheirLimits(t *testing.T) {
	const email = "junto@e2e.test"
	login, _ := loginTyped(t, email, createAccessKey(t))
	wrong := wrongCode(emailedCode(t, email))
	if got := atOnce(12, func(int) int { return enterCode(t, login, wrong) }); got[http.StatusUnprocessableEntity] != 4 {
		t.Errorf("12 wrong codes at once = %v, want 4 with another try left", got)
	}

	key := createAccessKey(t)
	people := []string{"par-1@e2e.test", "par-2@e2e.test", "par-3@e2e.test"}
	logins, codes := make([]typedLogin, len(people)), make([]string, len(people))
	for i, person := range people {
		logins[i], _ = loginTyped(t, person, key)
		codes[i] = emailedCode(t, person)
	}
	if got := atOnce(len(people), func(i int) int { return enterCode(t, logins[i], codes[i]) }); got[http.StatusOK] != 1 {
		t.Errorf("three people on an individual key at once = %v, want one in", got)
	}
}

func TestAV1InviteSignsUpOnePerson(t *testing.T) {
	inv := createInvite(t)
	token, err := connectiontoken.Parse(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	pass := func(email string) string {
		var out struct {
			AccessKey string `json:"access_key"`
		}
		askProvisiond(t, "", http.MethodPost, "/v2/auth/pass", map[string]string{"token": token.Invite, "email": email}, &out)
		return out.AccessKey
	}

	const first, second = "primeira@e2e.test", "segunda@e2e.test"
	login, status := loginTyped(t, first, pass(first))
	if status != http.StatusOK {
		t.Fatalf("signing up with the pass = %d", status)
	}
	if got := enterCode(t, login, emailedCode(t, first)); got != http.StatusOK {
		t.Fatalf("the code = %d", got)
	}
	if _, status := loginTyped(t, second, pass(second)); status != http.StatusGone {
		t.Errorf("a second person on an individual v1 invite = %d, want 410", status)
	}
}

// What a v1.1 app and its login command do: they show 4 digits and wait for the email's button.
func TestAV1ClientSignsInByTheButton(t *testing.T) {
	const email = "antiga@e2e.test"
	key := createAccessKey(t)
	var login typedLogin
	if status, body := postPublic(t, "/v2/auth/login", map[string]any{"email": email, "device_name": "e2e", "invite_code": key}, &login); status != http.StatusOK || len(login.Code) != 4 {
		t.Fatalf("a v1 login = %d %s, want a 4-digit code", status, body)
	}
	if got := enterCode(t, login, login.Code); got != http.StatusGone {
		t.Errorf("the shown code typed = %d, want 410", got)
	}
	poll := map[string]any{"request_id": login.RequestID, "poll_secret": login.PollSecret}
	var answer struct {
		Status string `json:"status"`
		Token  string `json:"session_token"`
	}
	if postPublic(t, "/v2/auth/poll", poll, &answer); answer.Status != "pending" {
		t.Errorf("before the button, the poll says %q", answer.Status)
	}
	confirmLogin(t, env.resend.waitEmail(t, email))
	if postPublic(t, "/v2/auth/poll", poll, &answer); answer.Status != "approved" || answer.Token == "" {
		t.Errorf("after the button, the poll says %+v", answer)
	}
}
