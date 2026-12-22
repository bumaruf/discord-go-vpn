package account

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// An invite pass stands for a v1 invite in a signup, wherever an access key goes. The app gets
// it from the server its v1 connection token names, over the pinned connection, so the token
// itself never reaches the server typed in the sign-in screen. It serves one email, for as long
// as a login request.
const passPrefix = "pass."

// InvitePass gives email a pass for the invite.
func (s *Service) InvitePass(inviteID, email string) string {
	return s.pass(inviteID, email, s.now().Add(RequestTTL).Unix())
}

func (s *Service) pass(inviteID, email string, expiresAt int64) string {
	body := passPrefix + inviteID + "." + strconv.FormatInt(expiresAt, 10)
	mac := hmac.New(sha256.New, s.passSecret)
	mac.Write([]byte(body + ":" + email))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// passInvite is the invite of a pass given to email, unless it expired.
func (s *Service) passInvite(pass, email string) (inviteID string, ok bool) {
	body, found := strings.CutPrefix(pass, passPrefix)
	parts := strings.Split(body, ".")
	if !found || len(parts) != 3 {
		return "", false
	}
	expiresAt, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || !s.now().Before(time.Unix(expiresAt, 0)) || !hmac.Equal([]byte(pass), []byte(s.pass(parts[0], email, expiresAt))) {
		return "", false
	}
	return parts[0], true
}
