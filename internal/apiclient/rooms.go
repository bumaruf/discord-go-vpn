package apiclient

import (
	"context"
	"net/url"
)

type Member struct {
	AccountID string `json:"account_id"`
	Nickname  string `json:"nickname"`
	Address   string `json:"address"`
	Owner     bool   `json:"owner"`
	Online    bool   `json:"online"`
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
