package store

import "testing"

func TestAKeyIsFullAtItsLimit(t *testing.T) {
	two := 2
	for _, c := range []struct {
		limit *int
		count int
		want  bool
	}{{&two, 1, false}, {&two, 2, true}, {nil, 1000, false}} {
		if got := (signupInviteDoc{MaxSignups: c.limit, SignupCount: c.count}).full(); got != c.want {
			t.Errorf("full with limit %v and %d signups = %v, want %v", c.limit, c.count, got, c.want)
		}
	}
}
