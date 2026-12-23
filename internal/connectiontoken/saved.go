package connectiontoken

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
)

// What the person reads when a typed token fails, in the Android app.
const (
	MalformedHelp = "Isso não parece um token de conexão. Ele começa com dgv1_ e vem inteiro, numa linha só."
	RefusedHelp   = "Esse token não foi aceito: o acesso pode ter sido revogado."
	EndedHelp     = "O token não conecta mais. Entre com a sua conta: se ainda não tem uma, basta o seu e-mail, porque um token ainda ativo vale como chave de acesso."
)

type Validation int

const (
	Accepted Validation = iota
	Refused
	Unavailable
	// Ended is a server that no longer connects by token, which still stands for an access key.
	Ended
)

// Validate checks a token by acquiring a real lease. On Accepted the caller owns the
// returned lease, so it does not lease a second time.
func Validate(prov profile.Provisioning) (Validation, *profile.Source) {
	src, err := profile.Open("", prov)
	if err == nil {
		return Accepted, src
	}

	// A refusal discards the saved token, so a 429, a 5xx or no answer at all must never
	// count as one.
	if profile.IsRefusal(err) {
		return Refused, nil
	}
	if profile.TokensEnded(err) {
		return Ended, nil
	}
	return Unavailable, nil
}

// tokenPath is in the user config dir rather than beside the executable, which on Windows
// often sits in a folder the program cannot write to.
func tokenPath() (string, error) {
	return appdir.Path("token")
}

func Saved() string {
	path, err := tokenPath()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// Save keeps the token for the next run. A token replaced while the client runs
// is saved right away, like one the server couldn't answer about: a refusal on
// the next run discards it.
func Save(token Token) {
	path, err := tokenPath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	// A failed write only means the next run has no token.
	_ = os.WriteFile(path, []byte(token.String()+"\n"), 0o600)
}

// Forget drops the saved token.
func Forget() {
	if path, err := tokenPath(); err == nil {
		_ = os.Remove(path)
	}
}
