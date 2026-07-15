package room

import (
	"sync"
	"testing"

	"camelup/internal/protocol"
)

type mockConn struct {
	mu   sync.Mutex
	msgs []protocol.S2CMsg
}

func (m *mockConn) Send(msg protocol.S2CMsg) {
	m.mu.Lock()
	m.msgs = append(m.msgs, msg)
	m.mu.Unlock()
}
func (m *mockConn) Close() {}
func (m *mockConn) lastType() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.msgs) == 0 {
		return ""
	}
	return m.msgs[len(m.msgs)-1].Type
}

func TestJoinAndStart(t *testing.T) {
	r := NewRoom()
	c1, c2 := &mockConn{}, &mockConn{}
	idx1, tok1, err := r.Join("甲", "", c1)
	if err != nil || idx1 != 0 || tok1 == "" {
		t.Fatalf("甲加入失败: idx=%d tok=%s err=%v", idx1, tok1, err)
	}
	idx2, _, err := r.Join("乙", "", c2)
	if err != nil || idx2 != 1 {
		t.Fatalf("乙加入失败: idx=%d err=%v", idx2, err)
	}
	if err := r.StartGame(); err != nil {
		t.Fatalf("开始失败: %v", err)
	}
	if r.game.Phase != 1 { // PhasePlaying
		t.Fatal("应进入进行中阶段")
	}
}

func TestJoinReconnect(t *testing.T) {
	r := NewRoom()
	c1 := &mockConn{}
	_, tok, _ := r.Join("甲", "", c1)
	r.Join("乙", "", &mockConn{})
	r.Disconnect(0)
	// 重连
	c3 := &mockConn{}
	idx, _, err := r.Join("甲", tok, c3)
	if err != nil || idx != 0 {
		t.Fatalf("重连失败: idx=%d err=%v", idx, err)
	}
	if !r.seats[0].Online {
		t.Fatal("重连后应在线")
	}
}

func TestJoinMaxPlayers(t *testing.T) {
	r := NewRoom()
	for i := 0; i < 8; i++ {
		_, _, err := r.Join("玩家"+string(rune('A'+i)), "", &mockConn{})
		if err != nil {
			t.Fatalf("第%d人加入失败: %v", i+1, err)
		}
	}
	_, _, err := r.Join("第九人", "", &mockConn{})
	if err == nil {
		t.Fatal("第9人应被拒绝")
	}
}

func TestHandleActionRoll(t *testing.T) {
	r := NewRoom()
	c1, c2 := &mockConn{}, &mockConn{}
	r.Join("甲", "", c1)
	r.Join("乙", "", c2)
	r.StartGame()
	cur := r.game.Current
	err := r.HandleAction(cur, protocol.C2SMsg{Type: protocol.C2SRoll})
	if err != nil {
		t.Fatalf("掷骰失败: %v", err)
	}
	// 广播后客户端应收到快照
	if c1.lastType() != protocol.S2CSnapshot {
		t.Fatalf("甲应收到快照，得到 %s", c1.lastType())
	}
}
