package ws

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"camelup/internal/protocol"
	"camelup/internal/room"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

// protocol.C2SMsg / S2CMsg 的中文字段名不属于 Unicode 大写字母类别，
// 因此在包外（如本测试所在的 ws 包）无法通过结构体字面量直接构造/访问，
// 只能拿到导出的访问方法（Nick()/Color()/...）。测试中我们改用与
// c2s.go / s2c.go 内部 wire 结构一致的本地镜像结构体，直接收发 JSON。

// wireC2S 与 protocol 包内部 c2sWire 的 JSON 形状一致。
type wireC2S struct {
	Type  string `json:"type"`
	Nick  string `json:"昵称,omitempty"`
	Token string `json:"token,omitempty"`
	Color string `json:"颜色,omitempty"`
	Pos   int    `json:"位置,omitempty"`
	Tile  string `json:"板块类型,omitempty"`
}

// wireS2C 与 protocol 包内部 s2cWire 的 JSON 形状一致。
type wireS2C struct {
	Type    string   `json:"type"`
	Err     string   `json:"错误,omitempty"`
	Players []string `json:"玩家列表,omitempty"`
	Current int      `json:"当前玩家,omitempty"`
}

func dialTestServer(t *testing.T, srv *httptest.Server) (*websocket.Conn, context.Context, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	url := "ws" + srv.URL[4:] // http→ws
	c, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		cancel()
		t.Fatalf("连接失败: %v", err)
	}
	return c, ctx, cancel
}

// joinAndDrain 发送加入请求并读取随后的大厅广播与 token 消息。
//
// 注意收发顺序：room.Room.Join 在返回前会同步调用 broadcastLobbyLocked，
// 该广播会立即发给新席位自己的连接；ws.Handler 收到 Join 返回值后才发送
// token 消息。因此客户端实际收到的顺序是「大厅」在前、「token」在后。
func joinAndDrain(t *testing.T, ctx context.Context, c *websocket.Conn, nick string) (token string) {
	t.Helper()
	if err := wsjson.Write(ctx, c, wireC2S{Type: protocol.C2SJoin, Nick: nick}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	var lobby wireS2C
	if err := wsjson.Read(ctx, c, &lobby); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if lobby.Type != protocol.S2CLobby {
		t.Fatalf("应收到大厅消息，得到 %+v", lobby)
	}
	var tok wireS2C
	if err := wsjson.Read(ctx, c, &tok); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if tok.Type != "token" {
		t.Fatalf("应收到 token 消息，得到 %+v", tok)
	}
	if tok.Err == "" {
		t.Fatal("token 不应为空")
	}
	return tok.Err
}

func TestWSJoinAndReceiveLobby(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(Handler(r))
	defer srv.Close()

	c, ctx, cancel := dialTestServer(t, srv)
	defer cancel()
	defer c.CloseNow()

	if err := wsjson.Write(ctx, c, wireC2S{Type: protocol.C2SJoin, Nick: "甲"}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}

	var msg wireS2C
	if err := wsjson.Read(ctx, c, &msg); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if msg.Type != protocol.S2CLobby {
		t.Fatalf("应收到大厅消息，得到 %s", msg.Type)
	}
	if len(msg.Players) != 1 || msg.Players[0] != "甲" {
		t.Fatalf("玩家列表不对: %v", msg.Players)
	}

	var tokMsg wireS2C
	if err := wsjson.Read(ctx, c, &tokMsg); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if tokMsg.Type != "token" {
		t.Fatalf("应收到 token 消息，得到 %s", tokMsg.Type)
	}
	if tokMsg.Err == "" {
		t.Fatal("token 不应为空")
	}
}

func TestWSReconnectWithToken(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(Handler(r))
	defer srv.Close()

	c1, ctx1, cancel1 := dialTestServer(t, srv)
	defer cancel1()
	tok := joinAndDrain(t, ctx1, c1, "甲")
	c1.CloseNow()

	c2, ctx2, cancel2 := dialTestServer(t, srv)
	defer cancel2()
	defer c2.CloseNow()

	if err := wsjson.Write(ctx2, c2, wireC2S{Type: protocol.C2SJoin, Token: tok}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	var lobby wireS2C
	if err := wsjson.Read(ctx2, c2, &lobby); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if lobby.Type != protocol.S2CLobby || len(lobby.Players) != 1 {
		t.Fatalf("重连后应收到大厅消息: %+v", lobby)
	}
}

func TestWSReconnectWithBadTokenFails(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(Handler(r))
	defer srv.Close()

	c, ctx, cancel := dialTestServer(t, srv)
	defer cancel()
	defer c.CloseNow()

	if err := wsjson.Write(ctx, c, wireC2S{Type: protocol.C2SJoin, Token: "无效token"}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	var msg wireS2C
	if err := wsjson.Read(ctx, c, &msg); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if msg.Type != protocol.S2CError {
		t.Fatalf("应收到错误消息，得到 %+v", msg)
	}
}

func TestWSStartGameRequiresHost(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(Handler(r))
	defer srv.Close()

	// 玩家甲（房主）
	c1, ctx1, cancel1 := dialTestServer(t, srv)
	defer cancel1()
	defer c1.CloseNow()
	joinAndDrain(t, ctx1, c1, "甲")

	// 玩家乙（非房主）
	c2, ctx2, cancel2 := dialTestServer(t, srv)
	defer cancel2()
	defer c2.CloseNow()

	joinAndDrain(t, ctx2, c2, "乙")

	// 甲会再收到一条大厅广播（乙加入）
	var lobby1b wireS2C
	if err := wsjson.Read(ctx1, c1, &lobby1b); err != nil {
		t.Fatalf("接收失败: %v", err)
	}

	// 乙尝试开始游戏，应被拒绝
	if err := wsjson.Write(ctx2, c2, wireC2S{Type: protocol.C2SStart}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	var errMsg wireS2C
	if err := wsjson.Read(ctx2, c2, &errMsg); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if errMsg.Type != protocol.S2CError {
		t.Fatalf("应收到错误消息，得到 %s", errMsg.Type)
	}

	// 甲（房主）开始游戏，应成功，双方都收到快照
	if err := wsjson.Write(ctx1, c1, wireC2S{Type: protocol.C2SStart}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	var snap1, snap2 wireS2C
	if err := wsjson.Read(ctx1, c1, &snap1); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if snap1.Type != protocol.S2CSnapshot {
		t.Fatalf("甲应收到快照消息，得到 %s", snap1.Type)
	}
	if err := wsjson.Read(ctx2, c2, &snap2); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if snap2.Type != protocol.S2CSnapshot {
		t.Fatalf("乙应收到快照消息，得到 %s", snap2.Type)
	}
}

func TestWSActionBeforeJoinFails(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(Handler(r))
	defer srv.Close()

	c, ctx, cancel := dialTestServer(t, srv)
	defer cancel()
	defer c.CloseNow()

	if err := wsjson.Write(ctx, c, wireC2S{Type: protocol.C2SRoll}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	var msg wireS2C
	if err := wsjson.Read(ctx, c, &msg); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if msg.Type != protocol.S2CError {
		t.Fatalf("应收到错误消息，得到 %s", msg.Type)
	}
}

func TestWSMalformedMessage(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(Handler(r))
	defer srv.Close()

	c, ctx, cancel := dialTestServer(t, srv)
	defer cancel()
	defer c.CloseNow()

	if err := c.Write(ctx, websocket.MessageText, []byte("不是 JSON")); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	var msg wireS2C
	if err := wsjson.Read(ctx, c, &msg); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if msg.Type != protocol.S2CError {
		t.Fatalf("应收到错误消息，得到 %s", msg.Type)
	}
}

func TestWSDisconnectDoesNotCrashRoom(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(Handler(r))
	defer srv.Close()

	c1, ctx1, cancel1 := dialTestServer(t, srv)
	defer cancel1()
	joinAndDrain(t, ctx1, c1, "甲")

	c2, ctx2, cancel2 := dialTestServer(t, srv)
	defer cancel2()
	defer c2.CloseNow()

	c1.CloseNow()

	// 甲断线后，乙加入应仍成功（房间未崩溃），且能收到含 2 名玩家的大厅广播。
	if err := wsjson.Write(ctx2, c2, wireC2S{Type: protocol.C2SJoin, Nick: "乙"}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	var lobby2 wireS2C
	if err := wsjson.Read(ctx2, c2, &lobby2); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if lobby2.Type != protocol.S2CLobby || len(lobby2.Players) != 2 {
		t.Fatalf("大厅应有 2 名玩家: %v", lobby2)
	}
	var tok2 wireS2C
	if err := wsjson.Read(ctx2, c2, &tok2); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if tok2.Type != "token" {
		t.Fatalf("应收到 token 消息，得到 %s", tok2.Type)
	}
}
