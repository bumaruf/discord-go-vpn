package apiclient

import (
	"context"
	"fmt"
	"net/url"
)

// Member is an account in a room. Online means reachable there; SwitchedOff, connected with
// this room turned off. Both are false without a connection.
type Member struct {
	AccountID   string `json:"account_id"`
	Nickname    string `json:"nickname"`
	Address     string `json:"address"`
	Owner       bool   `json:"owner"`
	Online      bool   `json:"online"`
	SwitchedOff bool   `json:"switched_off"`
}

type Room struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Code       string   `json:"code"`
	OwnerID    string   `json:"owner_id"`
	MaxMembers int      `json:"max_members"`
	Subnet     string   `json:"subnet"`
	CreatedAt  string   `json:"created_at"`
	Members    []Member `json:"members"`
}

type roomList struct {
	Rooms []Room `json:"rooms"`
}

type CreateRoom struct {
	Name       string `json:"name"`
	MaxMembers int    `json:"max_members"`
}

// RoomPreview is what a room code shows before joining.
type RoomPreview struct {
	Name          string `json:"name"`
	Code          string `json:"code"`
	OwnerNickname string `json:"owner_nickname"`
	Members       int    `json:"members"`
	MaxMembers    int    `json:"max_members"`
}

type joinRequest struct {
	Code string `json:"code"`
}

func roomPath(id string) string { return "/v2/rooms/" + url.PathEscape(id) }

func (c *Client) Rooms(ctx context.Context) ([]Room, error) {
	var out roomList
	err := c.do(ctx, "GET", "/v2/rooms", nil, &out)
	return out.Rooms, err
}

func (c *Client) CreateRoom(ctx context.Context, req CreateRoom) (Room, error) {
	var out Room
	err := c.do(ctx, "POST", "/v2/rooms", req, &out)
	return out, err
}

func (c *Client) JoinRoom(ctx context.Context, code string) (Room, error) {
	var out Room
	err := c.do(ctx, "POST", "/v2/rooms/join", joinRequest{Code: code}, &out)
	return out, err
}

func (c *Client) PreviewRoom(ctx context.Context, code string) (RoomPreview, error) {
	var out RoomPreview
	err := c.do(ctx, "GET", "/v2/room-codes/"+url.PathEscape(code), nil, &out)
	return out, err
}

func (c *Client) LeaveRoom(ctx context.Context, id string) error {
	return c.do(ctx, "POST", roomPath(id)+"/leave", struct{}{}, nil)
}

func (c *Client) DeleteRoom(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", roomPath(id), nil, nil)
}

type accountRef struct {
	AccountID string `json:"account_id"`
}

// UpdateRoom renames the room or changes its limit; only its owner may.
func (c *Client) UpdateRoom(ctx context.Context, id string, req CreateRoom) (Room, error) {
	var out Room
	err := c.do(ctx, "PATCH", roomPath(id), req, &out)
	return out, err
}

func (c *Client) KickMember(ctx context.Context, id, accountID string) (Room, error) {
	var out Room
	err := c.do(ctx, "POST", roomPath(id)+"/kick", accountRef{AccountID: accountID}, &out)
	return out, err
}

func (c *Client) TransferRoom(ctx context.Context, id, accountID string) (Room, error) {
	var out Room
	err := c.do(ctx, "POST", roomPath(id)+"/transfer", accountRef{AccountID: accountID}, &out)
	return out, err
}

// RotateCode gives the room a new code; the old one stops working.
func (c *Client) RotateCode(ctx context.Context, id string) (Room, error) {
	var out Room
	err := c.do(ctx, "POST", roomPath(id)+"/code", struct{}{}, &out)
	return out, err
}

// Event is one line of the rooms' activity.
type Event struct {
	ID             string `json:"id"`
	RoomID         string `json:"room_id"`
	RoomName       string `json:"room_name"`
	Kind           string `json:"kind"`
	ActorID        string `json:"actor_id"`
	ActorNickname  string `json:"actor_nickname"`
	TargetID       string `json:"target_id,omitempty"`
	TargetNickname string `json:"target_nickname,omitempty"`
	Detail         string `json:"detail,omitempty"`
	At             string `json:"at"`
}

type activity struct {
	Events []Event `json:"events"`
}

func (c *Client) Activity(ctx context.Context, limit int) ([]Event, error) {
	var out activity
	err := c.do(ctx, "GET", fmt.Sprintf("/v2/activity?limit=%d", limit), nil, &out)
	return out.Events, err
}

// SignupLink is what an invite link shows before signing up.
type SignupLink struct {
	Label string `json:"label"`
}

func (c *Client) SignupLink(ctx context.Context, code string) (SignupLink, error) {
	var out SignupLink
	err := c.do(ctx, "GET", "/v2/signup-links/"+url.PathEscape(code), nil, &out)
	return out, err
}
