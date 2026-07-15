package protocol

import (
	"encoding/json"

	"camelup/internal/game"
)

// S2C type 常量。
const (
	S2CSnapshot = "快照"
	S2CEvents   = "事件"
	S2CError    = "错误"
	S2CLobby    = "大厅"
)

// S2CMsg 服务端→客户端消息。
//
// 与 C2SMsg 同理：中文字段名在包内可直接访问，但需要 s2cWire 镜像结构
// 才能被 encoding/json 正确序列化（见 c2s.go 顶部说明）。
type S2CMsg struct {
	Type   string
	快照     *Snapshot
	事件     []game.Event
	错误     string
	当前玩家   int
	玩家列表   []string
}

// s2cWire 与 S2CMsg 对应的 JSON 编码镜像（字段需可导出）。
type s2cWire struct {
	Type    string       `json:"type"`
	Snap    *Snapshot    `json:"快照,omitempty"`
	Events  []game.Event `json:"事件,omitempty"`
	Err     string       `json:"错误,omitempty"`
	Current int          `json:"当前玩家,omitempty"`
	Players []string     `json:"玩家列表,omitempty"`
}

// NewSnapshotMsg 构造快照消息（供包外访问未导出的中文字段）。
func NewSnapshotMsg(snap *Snapshot, events []game.Event) S2CMsg {
	return S2CMsg{Type: S2CSnapshot, 快照: snap, 事件: events}
}

// NewLobbyMsg 构造大厅消息。
func NewLobbyMsg(players []string) S2CMsg {
	return S2CMsg{Type: S2CLobby, 玩家列表: players}
}

// NewErrorMsg 构造错误消息。
func NewErrorMsg(errMsg string) S2CMsg {
	return S2CMsg{Type: S2CError, 错误: errMsg}
}

// Marshal 序列化为 JSON。
func (m S2CMsg) Marshal() ([]byte, error) {
	return json.Marshal(s2cWire{
		Type:    m.Type,
		Snap:    m.快照,
		Events:  m.事件,
		Err:     m.错误,
		Current: m.当前玩家,
		Players: m.玩家列表,
	})
}
