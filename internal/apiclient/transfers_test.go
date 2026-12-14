package apiclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTransferCallsReachTheirRoutes(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, fmt.Sprintf("%s %s %s", r.Method, r.URL.Path, body))
		if r.URL.Path == "/v2/transfers" && r.Method == http.MethodGet {
			fmt.Fprint(w, `{"transfers":[{"id":"t1","state":"open","role":"sender","files":1,"bytes":2,"expires_at":"2026-12-14T02:10:00Z","code":"0042"}]}`)
			return
		}
		fmt.Fprint(w, `{"id":"t1","state":"accepted","role":"receiver","peer_nickname":"otavio","files":1,"bytes":2,"expires_at":"2026-12-14T02:10:00Z","pairing":{"pubkey":"k","address":"10.20.0.2","peer_address":"10.20.0.1","secret":"s"}}`)
	}))
	defer srv.Close()
	c := &Client{Server: srv.URL, Session: "gvs_x"}
	ctx := context.Background()

	if _, err := c.CreateTransfer(ctx, 1, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ClaimTransfer(ctx, "0042"); err != nil {
		t.Fatal(err)
	}
	tr, err := c.AcceptTransfer(ctx, "t1")
	if err != nil || tr.Pairing == nil || tr.Pairing.PeerAddress != "10.20.0.1" || tr.PeerNickname != "otavio" {
		t.Fatalf("accept = %+v, %v", tr, err)
	}
	if _, err := c.Transfer(ctx, "t1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CloseTransfer(ctx, "t1", TransferDone); err != nil {
		t.Fatal(err)
	}
	list, err := c.Transfers(ctx)
	if err != nil || len(list) != 1 || list[0].Code != "0042" {
		t.Fatalf("list = %+v, %v", list, err)
	}

	want := []string{
		`POST /v2/transfers {"files":1,"bytes":2}`,
		`POST /v2/transfers/claim {"code":"0042"}`,
		`POST /v2/transfers/t1/accept `,
		`GET /v2/transfers/t1 `,
		`POST /v2/transfers/t1/close {"outcome":"done"}`,
		`GET /v2/transfers `,
	}
	got, _ := json.MarshalIndent(calls, "", " ")
	if len(calls) != len(want) {
		t.Fatalf("calls = %s", got)
	}
	for i := range want {
		if calls[i] != want[i] && calls[i] != want[i]+"\n" {
			t.Errorf("call %d = %q, want %q", i, calls[i], want[i])
		}
	}
}
