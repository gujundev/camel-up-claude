package integration_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"camelup/internal/protocol"
	"camelup/internal/room"
	"camelup/internal/ws"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

// 本测试位于 integration_test 包（外部测试包），protocol.C2SMsg / S2CMsg /
// Snapshot 的中文字段名对包外不可见（见 protocol/c2s.go、s2c.go、
// snapshot.go 顶部说明）。因此这里镜像出与内部 wire 结构 JSON 形状一致的
// 本地结构体，直接收发 JSON——与 internal/ws/handler_test.go 采用的方式
// 相同。

// wireC2S 与 protocol 包内部 c2sWire 的 JSON 形状一致。
type wireC2S struct {
	Type  string `json:"type"`
	Nick  string `json:"昵称,omitempty"`
	Token string `json:"token,omitempty"`
	Color string `json:"颜色,omitempty"`
	Pos   int    `json:"位置,omitempty"`
	Tile  string `json:"板块类型,omitempty"`
}

// wireSnapshot 只镜像本测试需要断言的快照字段，其余字段用 json.RawMessage
// 会更繁琐，此处按需精简（与 protocol.snapshotWire 的 JSON tag 保持一致）。
type wireSnapshot struct {
	Phase       string `json:"阶段"`
	Current     int    `json:"当前玩家"`
	PyramidLeft int    `json:"金字塔剩余"`
}

// wireS2C 与 protocol 包内部 s2cWire 的 JSON 形状一致。
type wireS2C struct {
	Type    string        `json:"type"`
	Snap    *wireSnapshot `json:"快照,omitempty"`
	Err     string        `json:"错误,omitempty"`
	Current int           `json:"当前玩家,omitempty"`
	Players []string      `json:"玩家列表,omitempty"`
}

func dial(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	return c
}

func send(t *testing.T, c *websocket.Conn, msg wireC2S) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, c, msg); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
}

func recv(t *testing.T, c *websocket.Conn) wireS2C {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var msg wireS2C
	if err := wsjson.Read(ctx, c, &msg); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	return msg
}

// recvUntil 持续读取消息，直到遇到指定类型（用于跳过顺序不固定的中间广播）。
func recvUntil(t *testing.T, c *websocket.Conn, typ string) wireS2C {
	t.Helper()
	for i := 0; i < 20; i++ {
		msg := recv(t, c)
		if msg.Type == typ {
			return msg
		}
	}
	t.Fatalf("未收到类型 %s 的消息", typ)
	return wireS2C{}
}

// TestFullGameFlow 验证端到端流程：2 人加入 → 房主开始游戏 → 掷骰子，
// 双方均能通过 WebSocket 正确收发协议消息并观察到一致的快照状态。
func TestFullGameFlow(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(ws.Handler(r))
	defer srv.Close()
	url := "ws" + srv.URL[len("http"):]

	c1 := dial(t, url)
	defer c1.CloseNow()
	c2 := dial(t, url)
	defer c2.CloseNow()

	// 加入：先收到大厅广播，再收到 token（见 ws/handler_test.go 中
	// joinAndDrain 的顺序说明）。
	send(t, c1, wireC2S{Type: protocol.C2SJoin, Nick: "甲"})
	recvUntil(t, c1, protocol.S2CLobby)
	tok1 := recvUntil(t, c1, "token")
	if tok1.Err == "" {
		t.Fatal("甲的 token 不应为空")
	}

	send(t, c2, wireC2S{Type: protocol.C2SJoin, Nick: "乙"})
	recvUntil(t, c2, protocol.S2CLobby)
	tok2 := recvUntil(t, c2, "token")
	if tok2.Err == "" {
		t.Fatal("乙的 token 不应为空")
	}

	// 甲加入乙之后，甲还会再收到一条大厅广播（乙加入的通知），先排掉。
	recvUntil(t, c1, protocol.S2CLobby)

	// 房主（甲）开始游戏，双方都应收到快照。
	send(t, c1, wireC2S{Type: protocol.C2SStart})
	snap1 := recvUntil(t, c1, protocol.S2CSnapshot)
	if snap1.Snap == nil {
		t.Fatal("甲应收到快照")
	}
	if snap1.Snap.Phase != "进行中" {
		t.Fatalf("阶段应为进行中，得到 %s", snap1.Snap.Phase)
	}
	if snap1.Snap.PyramidLeft != 5 {
		t.Fatalf("初始金字塔应剩5，得到 %d", snap1.Snap.PyramidLeft)
	}

	snap1b := recvUntil(t, c2, protocol.S2CSnapshot)
	if snap1b.Snap == nil || snap1b.Snap.Phase != "进行中" {
		t.Fatalf("乙应收到进行中快照，得到 %+v", snap1b.Snap)
	}

	// 当前玩家掷骰子。
	cur := snap1.Snap.Current
	roller, other := c1, c2
	if cur == 1 {
		roller, other = c2, c1
	}
	send(t, roller, wireC2S{Type: protocol.C2SRoll})

	snap2 := recvUntil(t, roller, protocol.S2CSnapshot)
	if snap2.Snap == nil {
		t.Fatal("掷骰后应收到快照")
	}
	if snap2.Snap.PyramidLeft != 4 {
		t.Fatalf("掷骰后金字塔应剩4，得到 %d", snap2.Snap.PyramidLeft)
	}

	snap2b := recvUntil(t, other, protocol.S2CSnapshot)
	if snap2b.Snap == nil || snap2b.Snap.PyramidLeft != 4 {
		t.Fatalf("另一方也应收到掷骰后快照(剩4)，得到 %+v", snap2b.Snap)
	}

	t.Log("端到端流程验证通过")
}
