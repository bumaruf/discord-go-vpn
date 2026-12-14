package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"
)

func TestUsageIsInPortuguese(t *testing.T) {
	var out bytes.Buffer
	fs := flag.NewFlagSet("shade", flag.ContinueOnError)
	fs.SetOutput(&out)
	fs.String("c", "", "perfil .conf do WireGuard")
	fs.String("token", "", "atalho: o token de conexão")
	fs.Usage = func() { printUsage(fs) }

	if err := fs.Parse([]string{"-h"}); err != flag.ErrHelp {
		t.Fatalf("Parse(-h) = %v, want flag.ErrHelp", err)
	}
	help := out.String()
	if !strings.HasPrefix(help, "Uso de shade:") {
		t.Errorf("help lacks the Portuguese header:\n%s", help)
	}
	if !strings.Contains(help, "-token") || !strings.Contains(help, "-c") {
		t.Errorf("help misses -token or -c:\n%s", help)
	}
}

func TestAnUnknownCommandIsRefused(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"bogus"}, "bogus"},
		{[]string{"-no-update", "rom"}, "rom"},
		{[]string{"-no-update"}, ""},
	} {
		fs := flag.NewFlagSet("shade", flag.ContinueOnError)
		fs.Bool("no-update", false, "")
		if err := fs.Parse(tc.args); err != nil {
			t.Fatal(err)
		}
		if got := unknownCommand(fs); got != tc.want {
			t.Errorf("unknownCommand(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestADroppedProfileIsNotACommand(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{`C:\Users\ana\Downloads\casa.CONF`}, `C:\Users\ana\Downloads\casa.CONF`},
		{[]string{"casa.conf", "extra"}, ""},
		{[]string{"bogus"}, ""},
	} {
		fs := flag.NewFlagSet("shade", flag.ContinueOnError)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatal(err)
		}
		if got := droppedProfile(fs); got != tc.want {
			t.Errorf("droppedProfile(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}
