package account_test

import (
	"context"
	"flag"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail/mailtest"
)

var update = flag.Bool("update", false, "rewrite the golden emails in testdata")

// sendLogin starts a login and returns its email, with the code the app shows.
func sendLogin(t *testing.T, appURL string, in account.LoginInput, admins ...string) (mail.Message, string) {
	t.Helper()
	store := accounttest.New()
	store.AddAccount(account.Account{Email: "rafa@exemplo.com", Nickname: "rafa"})
	store.AddInvite(accounttest.Invite{Key: keyA})
	outbox := &mailtest.Outbox{}
	svc := account.New(account.Options{
		Store:       store,
		Mail:        outbox,
		Now:         func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) },
		Random:      rand.NewChaCha8([32]byte{1}),
		AppURL:      appURL,
		AdminEmails: admins,
	})
	started, err := svc.StartLogin(context.Background(), in)
	if err != nil {
		t.Fatalf("StartLogin: %v", err)
	}
	m, ok := outbox.Last()
	if !ok {
		t.Fatal("no email sent")
	}
	return m, started.Code
}

func TestLoginEmail(t *testing.T) {
	m, code := sendLogin(t, "https://vpn.example.com/", account.LoginInput{Email: "rafa@exemplo.com", DeviceName: "PC de Rafa"})
	link := strings.TrimSpace(linkPattern.FindString(m.Text))
	if link == "" {
		t.Fatalf("no link in the text part:\n%s", m.Text)
	}

	if want := "Código " + code + ": confirmar entrada no PC de Rafa"; m.Subject != want {
		t.Errorf("subject = %q, want %q", m.Subject, want)
	}
	both := []string{
		"Alguém está entrando no Shade no PC de Rafa. Foi você?",
		link,
		"O link vale por 10 minutos e uma vez só.",
		"Não foi você?",
		"ninguém entra na sua conta.",
		"shade.bumaruf.dev",
	}
	for _, s := range both {
		if !strings.Contains(m.HTML, s) {
			t.Errorf("the HTML part lacks %q", s)
		}
		if !strings.Contains(m.Text, s) {
			t.Errorf("the text part lacks %q", s)
		}
	}
	if !strings.Contains(m.Text, "Código mostrado no app: "+code) {
		t.Errorf("the text part lacks the code:\n%s", m.Text)
	}

	for _, s := range []string{
		`<meta name="color-scheme" content="light dark">`,
		`<meta name="supported-color-schemes" content="light dark">`,
		"@media (prefers-color-scheme: light)",
		"max-width:600px",
		"Código " + code + ". Se não foi você, é só ignorar.&#847;&zwnj;&nbsp;", // the preview text, padded
		`<img src="https://vpn.example.com/mail/shade-icon.png" width="28" height="28" alt="Shade"`,
		"<v:roundrect", // the button in Outlook for Windows
		`href="` + link + `"`,
		"alguém tentou entrar no Shade com rafa@exemplo.com.",
	} {
		if !strings.Contains(m.HTML, s) {
			t.Errorf("the HTML part lacks %q", s)
		}
	}
	for _, d := range code {
		if !strings.Contains(m.HTML, ">"+string(d)+"</td>") {
			t.Errorf("the HTML part lacks the box of digit %c", d)
		}
	}
	for _, s := range []string{"<script", "<svg"} {
		if strings.Contains(strings.ToLower(m.HTML), s) {
			t.Errorf("the HTML part carries %s", s)
		}
	}
}

func TestLoginEmailWithoutDeviceName(t *testing.T) {
	m, code := sendLogin(t, "https://vpn.example.com", account.LoginInput{Email: "rafa@exemplo.com"})
	if want := "Código " + code + ": confirmar entrada no seu PC"; m.Subject != want {
		t.Errorf("subject = %q, want %q", m.Subject, want)
	}
	for _, part := range []string{m.HTML, m.Text} {
		if !strings.Contains(part, "Alguém está entrando no Shade no seu PC. Foi você?") {
			t.Errorf("a part lacks the heading without a PC name:\n%s", part)
		}
	}
}

func TestSignupEmail(t *testing.T) {
	m, code := sendLogin(t, "https://vpn.example.com", account.LoginInput{Email: "bia@exemplo.com", DeviceName: "bia-desktop", AccessKey: keyA, Nickname: "bia"})
	if want := "Código " + code + ": criar sua conta no Shade"; m.Subject != want {
		t.Errorf("subject = %q, want %q", m.Subject, want)
	}
	for _, s := range []string{
		"Criar sua conta no Shade",
		"Alguém pediu uma conta com este e-mail.",
		"nenhuma conta é criada.",
	} {
		if !strings.Contains(m.HTML, s) || !strings.Contains(m.Text, s) {
			t.Errorf("a part lacks %q", s)
		}
	}
	if !strings.Contains(m.HTML, "alguém tentou criar uma conta no Shade com bia@exemplo.com.") {
		t.Error("the HTML footer does not name the signup")
	}
}

func TestLoginEmailEscapesWhatComesFromOutside(t *testing.T) {
	login, _ := sendLogin(t, `https://vpn.example.com/a&b"`, account.LoginInput{Email: "rafa@exemplo.com", DeviceName: `<b>PC</b> "x"`})
	signup, _ := sendLogin(t, "https://vpn.example.com", account.LoginInput{Email: "o'neil&co@exemplo.com"}, "o'neil&co@exemplo.com")
	html := login.HTML + signup.HTML
	for _, raw := range []string{"<b>PC</b>", `"x"`, "o'neil&co@", `a&b"/auth/`} {
		if strings.Contains(html, raw) {
			t.Errorf("the HTML part carries %q unescaped", raw)
		}
	}
	for _, escaped := range []string{"&lt;b&gt;PC&lt;/b&gt; &#34;x&#34;", "o&#39;neil&amp;co@exemplo.com", "a&amp;b&#34;/auth/"} {
		if !strings.Contains(html, escaped) {
			t.Errorf("the HTML part lacks %q", escaped)
		}
	}
	if !strings.Contains(login.Text, `<b>PC</b> "x"`) {
		t.Errorf("the text part should keep the PC name as typed:\n%s", login.Text)
	}
}

// The email points at a file the panel serves, so moving it there breaks the image only in the inbox.
func TestLoginEmailIconIsInThePanel(t *testing.T) {
	m, _ := sendLogin(t, "https://vpn.example.com", account.LoginInput{Email: "rafa@exemplo.com"})
	src := regexp.MustCompile(`<img src="https://vpn\.example\.com/([^"]+)"`).FindStringSubmatch(m.HTML)
	if src == nil {
		t.Fatal("no icon in the HTML part")
	}
	if _, err := os.Stat(filepath.Join("../../../panel/public", src[1])); err != nil {
		t.Errorf("the panel does not serve the icon: %v", err)
	}
}

// TestLoginEmailGolden catches an unintended change in the emails; after an intended one,
// go test ./internal/provisiond/account -run Golden -update rewrites testdata.
func TestLoginEmailGolden(t *testing.T) {
	cases := map[string]account.LoginInput{
		"login":       {Email: "rafa@exemplo.com", DeviceName: "PC de Rafa"},
		"signup":      {Email: "bia@exemplo.com", DeviceName: "bia-desktop", AccessKey: keyA, Nickname: "bia"},
		"login-code":  {Email: "rafa@exemplo.com", DeviceName: "PC de Rafa", TypedCode: true},
		"signup-code": {Email: "bia@exemplo.com", DeviceName: "bia-desktop", AccessKey: keyA, TypedCode: true},
	}
	for name, in := range cases {
		m, _ := sendLogin(t, "https://vpn.bumaruf.dev", in)
		golden(t, name+".html", m.HTML)
		golden(t, name+".txt", m.Subject+"\n\n"+m.Text)
	}
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to write it)", err)
	}
	if got != string(want) {
		t.Errorf("%s changed; if on purpose, rerun with -update and review the diff\n--- got ---\n%s", path, got)
	}
}
