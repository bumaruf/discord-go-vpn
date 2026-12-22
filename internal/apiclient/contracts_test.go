package apiclient

import (
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
)

func TestWireShapesMatchFixtures(t *testing.T) {
	contracttest.AssertRoundTrip[LoginRequest](t, "auth-login-request-typed.json")
	contracttest.AssertRoundTrip[LoginResponse](t, "auth-login-response-typed.json")
	contracttest.AssertRoundTrip[LoginResponse](t, "auth-login-response-key-required.json")
	contracttest.AssertRoundTrip[codeRequest](t, "auth-code-request.json")
	contracttest.AssertRoundTrip[invitePassRequest](t, "auth-pass-request.json")
	contracttest.AssertRoundTrip[invitePass](t, "auth-pass-response.json")
	contracttest.AssertRoundTrip[SessionResponse](t, "auth-poll-response.json")
	contracttest.AssertRoundTrip[LoginQR](t, "auth-login-qr-response.json")
	contracttest.AssertRoundTrip[loginQRRedeem](t, "auth-login-qr-redeem-request.json")
	contracttest.AssertRoundTrip[Account](t, "account.json")
	contracttest.AssertRoundTrip[AccountUpdate](t, "account-update.json")
	contracttest.AssertRoundTrip[roomList](t, "rooms.json")
	contracttest.AssertRoundTrip[CreateRoom](t, "room-create.json")
	contracttest.AssertRoundTrip[RoomPreview](t, "room-preview.json")
	contracttest.AssertRoundTrip[ConnectRequest](t, "room-connect-request.json")
	contracttest.AssertRoundTrip[Connection](t, "room-connect-response.json")
	contracttest.AssertRoundTrip[RenewRequest](t, "room-renew-request.json")
	contracttest.AssertRoundTrip[Renewal](t, "room-renew-response.json")
	contracttest.AssertRoundTrip[peerList](t, "room-peers.json")
	contracttest.AssertRoundTrip[createTransfer](t, "transfer-create.json")
	contracttest.AssertRoundTrip[claimTransfer](t, "transfer-claim.json")
	contracttest.AssertRoundTrip[closeTransfer](t, "transfer-close.json")
	contracttest.AssertRoundTrip[Transfer](t, "transfer.json")
	contracttest.AssertRoundTrip[transferList](t, "transfers.json")
	contracttest.AssertRoundTrip[ShareLink](t, "share-link.json")
	contracttest.AssertRoundTrip[ShareVisit](t, "share-link-visit.json")
	contracttest.AssertRoundTrip[ShareAnswer](t, "share-link-answer.json")
	contracttest.AssertRoundTrip[ShareAnswer](t, "share-link-refusal.json")
}
