package account

import (
	_ "embed"
	"html"
	"strings"
	"text/template"

	vpnmail "github.com/bumaruf/discord-go-vpn/internal/provisiond/mail"
)

// The templates follow the approved email boards: tables and inline styles for the mail
// clients, dark by default with a light variant where the client honours prefers-color-scheme.
// The HTML one is a text/template because html/template drops the comments Outlook reads.
var (
	//go:embed message.html.tmpl
	htmlSource   string
	htmlTemplate = template.Must(template.New("html").Parse(htmlSource))

	//go:embed message.txt.tmpl
	textSource   string
	textTemplate = template.Must(template.New("text").Parse(textSource))
)

// iconPath is the Shade icon under the panel's public files (panel/public), at AppURL.
const iconPath = "/mail/shade-icon.png"

// loginMail is what the login email carries.
type loginMail struct {
	AppURL string
	To     string
	Device string
	Code   string
	Signup bool
}

// mailView is what the templates print, all plain text: html escapes it for the HTML part.
type mailView struct {
	Subject string
	Preview string
	Heading string
	Lead    string
	NotYou  string
	Reason  string
	Code    string
	Digits  []string
	Icon    string
	Email   string
}

// loginMessage is the email that confirms a login or a signup, by its code.
func loginMessage(m loginMail) (vpnmail.Message, error) {
	v := m.view()

	var text, body strings.Builder
	if err := textTemplate.Execute(&text, v); err != nil {
		return vpnmail.Message{}, err
	}
	if err := htmlTemplate.Execute(&body, v.html()); err != nil {
		return vpnmail.Message{}, err
	}
	return vpnmail.Message{To: m.To, Subject: v.Subject, HTML: body.String(), Text: text.String()}, nil
}

func (m loginMail) view() mailView {
	v := mailView{
		Preview: "Código " + m.Code + ". Se não foi você, é só ignorar.",
		Code:    m.Code,
		Icon:    m.AppURL + iconPath,
		Email:   m.To,
	}
	place := "no " + m.Device
	if m.Device == "" {
		place = "no seu PC"
	}
	if m.Signup {
		v.Subject = "criar sua conta no Shade"
		v.Heading = "Criar sua conta no Shade"
		v.NotYou = "nenhuma conta é criada."
		v.Reason = "criar uma conta no Shade"
		v.Lead = "Alguém pediu uma conta com este e-mail. Se foi você, digite este código no Shade."
	} else {
		v.Subject = "confirmar entrada " + place
		v.Heading = "Alguém está entrando no Shade " + place + ". Foi você?"
		v.NotYou = "ninguém entra na sua conta."
		v.Reason = "entrar no Shade"
		v.Lead = "Se foi, digite este código na tela de entrada."
	}
	v.Subject = "Código " + m.Code + ": " + v.Subject
	return v
}

func (v mailView) html() mailView {
	h := html.EscapeString
	return mailView{
		Subject: h(v.Subject),
		Preview: h(v.Preview),
		Heading: h(v.Heading),
		Lead:    h(v.Lead),
		NotYou:  h(v.NotYou),
		Reason:  h(v.Reason),
		Code:    h(v.Code),
		Icon:    h(v.Icon),
		Email:   h(v.Email),
	}
}
