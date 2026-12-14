package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
)

// runLogin signs in by email, or signs up with -invite, and saves the session.
func runLogin(args []string) int {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	server := fs.String("server", "", "servidor do Go VPN (o padrão é "+apiclient.DefaultServer+")")
	invite := fs.String("invite", "", "código do convite, para criar a conta")
	nickname := fs.String("nickname", "", "seu apelido nas salas, ao criar a conta")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Uso: govpn login [-server endereço] [-invite código -nickname apelido] [e-mail]")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)

	in := bufio.NewReader(os.Stdin)
	email := strings.TrimSpace(fs.Arg(0))
	if email == "" {
		email = prompt(in, "Seu e-mail: ")
	}
	if *invite != "" && strings.TrimSpace(*nickname) == "" {
		*nickname = prompt(in, "Como quer aparecer nas salas (apelido): ")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client := &apiclient.Client{Server: *server}
	login, err := client.Login(ctx, apiclient.LoginRequest{
		Email: email, DeviceName: apiclient.DeviceName(), InviteCode: strings.TrimSpace(*invite), Nickname: strings.TrimSpace(*nickname),
	})
	if err != nil {
		return fail(err)
	}
	fmt.Printf("\nMandamos um e-mail para %s.\nConfira se o código nele é %s e clique em Autorizar. Estou esperando…\n", email, login.Code)

	token, account, err := client.WaitApproval(ctx, login)
	if err != nil {
		return fail(err)
	}
	base, _ := apiclient.BaseURL(*server)
	if err := apiclient.SaveSession(apiclient.Session{Server: base, Token: token, Account: account}); err != nil {
		return fail(fmt.Errorf("não consegui salvar a sessão: %w", err))
	}
	fmt.Printf("Pronto, você entrou como %s.\n", account.Nickname)
	return 0
}

func runLogout([]string) int {
	sess, ok := apiclient.LoadSession()
	if !ok {
		fmt.Println("Você não está logado.")
		return 0
	}
	// A server that doesn't answer still loses the session here.
	_ = sess.Client().Logout(context.Background())
	apiclient.ForgetSession()
	// The service's rooms run on the session just revoked.
	if conn, err := dialService(); err == nil {
		_ = conn.Send(control.Request{Op: control.OpRoomsDown})
		conn.Close()
	}
	fmt.Println("Você saiu da conta.")
	return 0
}

// dialService reaches the service; tests replace it.
var dialService = control.Dial

// session returns the saved session, or tells the person to log in.
func session() (apiclient.Session, bool) {
	sess, ok := apiclient.LoadSession()
	if !ok {
		fmt.Fprintln(os.Stderr, "Você ainda não entrou na sua conta: rode govpn login")
	}
	return sess, ok
}

func prompt(in *bufio.Reader, label string) string {
	fmt.Print(label)
	line, _ := in.ReadString('\n')
	return strings.TrimSpace(line)
}

// fail prints err for a person and returns the exit code; a session the server
// dropped is forgotten, so the next command asks for a login.
func fail(err error) int {
	if apiclient.IsSignedOut(err) {
		apiclient.ForgetSession()
	}
	fmt.Fprintln(os.Stderr, errtext.Translate(err))
	return 1
}
