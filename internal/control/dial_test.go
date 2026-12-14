package control

import (
	"errors"
	"net"
	"slices"
	"testing"
)

func TestDialFirstTakesTheFirstThatAnswers(t *testing.T) {
	var tried []string
	conn, err := dialFirst([]string{"new", "old", "older"}, func(name string) (*Conn, error) {
		tried = append(tried, name)
		if name == "old" {
			a, _ := net.Pipe()
			return NewConn(a), nil
		}
		return nil, errors.New(name)
	})
	if err != nil || conn == nil {
		t.Fatalf("dialFirst = %v, %v", conn, err)
	}
	if !slices.Equal(tried, []string{"new", "old"}) {
		t.Fatalf("tried %v", tried)
	}
}

func TestDialFirstReportsTheCurrentName(t *testing.T) {
	_, err := dialFirst([]string{"new", "old"}, func(name string) (*Conn, error) { return nil, errors.New(name) })
	if err == nil || err.Error() != "new" {
		t.Fatalf("error = %v", err)
	}
}
