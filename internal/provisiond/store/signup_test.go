package store

import "testing"

func TestHowManyPeopleAnInviteSignsUp(t *testing.T) {
	five, zero := 5, 0
	cases := []struct {
		name string
		doc  signupInviteDoc
		want int // 0 for any number
	}{
		{"a key", signupInviteDoc{Kind: InviteGlobal, MaxSignups: &five}, 5},
		{"a key without limit", signupInviteDoc{Kind: InviteGlobal}, 0},
		{"an individual token", signupInviteDoc{TokenHash: "h", Kind: InviteIndividual, MaxLeases: &five}, 1},
		{"a token from before kinds", signupInviteDoc{TokenHash: "h"}, 1},
		{"a group token with a cap", signupInviteDoc{TokenHash: "h", Kind: InviteGlobal, MaxLeases: &five}, 5},
		{"a group token without cap", signupInviteDoc{TokenHash: "h", Kind: InviteGlobal, MaxLeases: &zero}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := 0
			if limit := c.doc.maxSignups(); limit != nil {
				got = *limit
			}
			if got != c.want {
				t.Errorf("maxSignups = %d, want %d", got, c.want)
			}
			if c.want == 0 {
				c.want = 1000
			} else if c.doc.SignupCount = c.want; !c.doc.full() {
				t.Error("not full at its limit")
			}
			if c.doc.SignupCount = c.want - 1; c.doc.full() {
				t.Error("full before its limit")
			}
		})
	}
}
