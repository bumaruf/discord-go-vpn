package account

import (
	"fmt"
	"html"

	vpnmail "github.com/bumaruf/discord-go-vpn/internal/provisiond/mail"
)

// loginMessage is the email with the button that confirms a login, in the panel's look.
func loginMessage(to, device, code, link string, signup bool) vpnmail.Message {
	if device == "" {
		device = "seu PC"
	}
	title := "Confirmar entrada no " + device
	if signup {
		title = "Criar sua conta no Go VPN"
	}

	text := fmt.Sprintf("%s\n\nCódigo mostrado no app: %s. Se não foi você, ignore este e-mail.\n\nAutorizar: %s\n\nO link vale por 10 minutos e uma vez só.\n", title, code, link)

	h := html.EscapeString
	body := fmt.Sprintf(`<!doctype html>
<html lang="pt-BR"><body style="margin:0;background:#000;color:#ededed;font-family:Geist,-apple-system,Segoe UI,Roboto,sans-serif">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="background:#000;padding:40px 16px"><tr><td align="center">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="max-width:440px;background:#0a0a0a;border:1px solid #242424;border-radius:12px;padding:32px">
<tr><td style="font-size:13px;color:#a1a1a1;padding-bottom:20px">Go VPN</td></tr>
<tr><td style="font-size:20px;font-weight:600;padding-bottom:12px">%s</td></tr>
<tr><td style="font-size:14px;line-height:22px;color:#a1a1a1;padding-bottom:24px">Código mostrado no app: <strong style="color:#ededed;font-family:'Geist Mono',ui-monospace,monospace;letter-spacing:2px">%s</strong>. Se não foi você, ignore este e-mail.</td></tr>
<tr><td style="padding-bottom:24px"><a href="%s" style="display:inline-block;background:#ededed;color:#0a0a0a;text-decoration:none;font-weight:600;font-size:14px;padding:12px 22px;border-radius:8px">Autorizar</a></td></tr>
<tr><td style="font-size:12px;color:#8f8f8f">O link vale por 10 minutos e uma vez só.</td></tr>
</table></td></tr></table></body></html>`, h(title), h(code), h(link))

	return vpnmail.Message{To: to, Subject: fmt.Sprintf("%s (código %s)", title, code), HTML: body, Text: text}
}
