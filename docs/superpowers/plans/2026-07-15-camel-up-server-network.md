# 计划 B —— Camel Up 服务端网络层 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在已完成的 `internal/game` 规则引擎之上，构建 WebSocket 通信层、房间管理、托管逻辑和 HTTP 入口，形成可独立运行的服务端程序。客户端通过 WebSocket 连接即可联机对战。

**Architecture:** 分 4 个 internal 包 + 1 个 cmd 入口。`protocol` 定义 C2S/S2C 消息与 JSON 编解码；`room` 管理席位/回合调度/广播/托管；`ws` 负责连接生命周期（握手/读写泵/心跳/重连）；`cmd/server` 拉起 HTTP→WebSocket 升级并监听。日志直接用 `log/slog` 带中文消息，不单独封包。

**Tech Stack:** Go 1.22+，`coder/websocket`（nhooyr），标准库 `log/slog`、`crypto/rand`、`encoding/json`、`net/http`。

## Global Constraints

- Go module 已存在：`camelup`，go 1.22。
- `internal/game` 已有全部规则，公开接口：`NewGame`、`Start`、`Apply`、`Action`、`ActionType`（及各常量）、`RNG`/`NewRNG`、`GameState`、`Event`、`Color`/`ColorName`/`RacingColors`、`TileKind`/`Oasis`/`Mirage`/`TileKindName`、`Phase`/`PhaseLobby`/`PhasePlaying`/`PhaseFinished`。
- 单一固定房间，进程内内存态，无 DB。
- 玩家 2–8 人；首位加入者为房主。
- 通信：WebSocket + JSON。消息用 `"type"` 字段分发。
- S2C 每次变化下发**完整快照 + 事件数组**组合帧。
- 断线托管：掉线玩家回合自动执行「掷骰子」。带 session token 重连可接管席位。
- 日志中文，复用 Event.Desc 作为中文事件流。
- 每个任务结束后立即 `git commit`。

---

### Task 1: 协议消息定义（internal/protocol）

**Files:**
- Create: `internal/protocol/c2s.go`
- Create: `internal/protocol/s2c.go`
- Create: `internal/protocol/snapshot.go`
- Test: `internal/protocol/protocol_test.go`

**Interfaces:**
- Consumes: `game.GameState`, `game.Event`, `game.Color`, `game.ColorName`, `game.TileKindName`, `game.Phase`, `game.LegBetTicket`, `game.RacingColors`
- Produces:
  - `type C2SMsg struct { Type string; 昵称 string; Token string; 颜色 string; 位置 int; 板块类型 string }`
  - `func ParseC2S(data []byte) (C2SMsg, error)`
  - `type S2CMsg struct { Type string; 快照 *Snapshot; 事件 []game.Event; 错误 string; 当前玩家 int; 玩家列表 []string }`
  - `func (m S2CMsg) Marshal() ([]byte, error)`
  - `type Snapshot struct` —— 客户端可渲染的完整状态 DTO（中文 key，颜色/阶段用中文字符串而非 int）
  - `func BuildSnapshot(g *game.GameState) *Snapshot`
  - C2S type 常量: `"加入房间"`, `"开始游戏"`, `"掷骰子"`, `"腿部下注"`, `"放置板块"`, `"冠军下注"`, `"垫底下注"`
  - S2C type 常量: `"快照"`, `"事件"`, `"错误"`, `"大厅"`

- [ ] **Step 1: 写测试 `protocol_test.go`**

```go
package protocol

import (
	"encoding/json"
	"testing"

	"camelup/internal/game"
)

func TestParseC2S(t *testing.T) {
	raw := `{"type":"加入房间","昵称":"甲"}`
	msg, err := ParseC2S([]byte(raw))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if msg.Type != "加入房间" || msg.昵称 != "甲" {
		t.Fatalf("解析结果不对: %+v", msg)
	}
}

func TestParseC2SBadJSON(t *testing.T) {
	_, err := ParseC2S([]byte(`not json`))
	if err == nil {
		t.Fatal("应报错")
	}
}

func TestS2CMarshal(t *testing.T) {
	msg := S2CMsg{Type: "错误", 错误: "非法操作"}
	data, err := msg.Marshal()
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var m map[string]any
	json.Unmarshal(data, &m)
	if m["type"] != "错误" || m["错误"] != "非法操作" {
		t.Fatalf("序列化结果不对: %s", data)
	}
}

func TestBuildSnapshot(t *testing.T) {
	g := game.NewGame([]string{"甲", "乙"})
	g.Phase = game.PhasePlaying
	g.Board.Spaces[3] = []game.Color{game.Red, game.Yellow}
	g.Board.Spaces[5] = []game.Color{game.Green}
	snap := BuildSnapshot(g)
	if snap.阶段 != "进行中" {
		t.Fatalf("阶段应为进行中，得到 %s", snap.阶段)
	}
	if len(snap.玩家) != 2 {
		t.Fatalf("应有2名玩家")
	}
	if snap.金字塔剩余 != 5 {
		t.Fatalf("金字塔应剩5，得到 %d", snap.金字塔剩余)
	}
	if len(snap.排名) == 0 {
		t.Fatal("排名不应为空")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/protocol/ -v`
Expected: FAIL（包不存在）。

- [ ] **Step 3: 实现 `c2s.go`**

```go
package protocol

import "encoding/json"

// C2S type 常量。
const (
	C2SJoin      = "加入房间"
	C2SStart     = "开始游戏"
	C2SRoll      = "掷骰子"
	C2SLegBet    = "腿部下注"
	C2SPlaceTile = "放置板块"
	C2SWinnerBet = "冠军下注"
	C2SLoserBet  = "垫底下注"
)

// C2SMsg 客户端→服务端消息。
type C2SMsg struct {
	Type   string `json:"type"`
	昵称     string `json:"昵称,omitempty"`
	Token  string `json:"token,omitempty"`
	颜色     string `json:"颜色,omitempty"`
	位置     int    `json:"位置,omitempty"`
	板块类型   string `json:"板块类型,omitempty"`
}

// ParseC2S 解析客户端 JSON 消息。
func ParseC2S(data []byte) (C2SMsg, error) {
	var msg C2SMsg
	err := json.Unmarshal(data, &msg)
	return msg, err
}
```

- [ ] **Step 4: 实现 `s2c.go`**

```go
package protocol

import "encoding/json"

import "camelup/internal/game"

// S2C type 常量。
const (
	S2CSnapshot = "快照"
	S2CEvents   = "事件"
	S2CError    = "错误"
	S2CLobby    = "大厅"
)

// S2CMsg 服务端→客户端消息。
type S2CMsg struct {
	Type   string       `json:"type"`
	快照     *Snapshot    `json:"快照,omitempty"`
	事件     []game.Event `json:"事件,omitempty"`
	错误     string       `json:"错误,omitempty"`
	当前玩家   int          `json:"当前玩家,omitempty"`
	玩家列表   []string     `json:"玩家列表,omitempty"`
}

// Marshal 序列化为 JSON。
func (m S2CMsg) Marshal() ([]byte, error) {
	return json.Marshal(m)
}
```

- [ ] **Step 5: 实现 `snapshot.go`**

```go
package protocol

import "camelup/internal/game"

// PlayerSnap 玩家快照。
type PlayerSnap struct {
	名字   string   `json:"名字"`
	金币   int      `json:"金币"`
	腿部牌  int      `json:"腿部牌数"`
	冠军牌剩 []string `json:"冠军牌剩余"`
	垫底牌剩 []string `json:"垫底牌剩余"`
}

// SpaceSnap 一个赛道格的骆驼叠序。
type SpaceSnap struct {
	格号 int      `json:"格号"`
	骆驼 []string `json:"骆驼"`
}

// TileSnap 板块快照。
type TileSnap struct {
	位置 int    `json:"位置"`
	类型 string `json:"类型"`
	主人 int    `json:"主人"`
}

// LegBetSnap 腿部下注牌余量。
type LegBetSnap struct {
	颜色 string `json:"颜色"`
	剩余 int    `json:"剩余"`
	顶牌面值 int  `json:"顶牌面值"`
}

// Snapshot 客户端可渲染的完整状态 DTO。
type Snapshot struct {
	阶段     string       `json:"阶段"`
	腿      int          `json:"腿"`
	当前玩家   int          `json:"当前玩家"`
	玩家     []PlayerSnap `json:"玩家"`
	赛道     []SpaceSnap  `json:"赛道"`
	终点     []string     `json:"终点"`
	板块     []TileSnap   `json:"板块"`
	金字塔剩余  int          `json:"金字塔剩余"`
	腿部下注牌  []LegBetSnap `json:"腿部下注牌"`
	排名     []string     `json:"排名"`
}

var phaseNames = map[game.Phase]string{
	game.PhaseLobby:    "等待中",
	game.PhasePlaying:  "进行中",
	game.PhaseFinished: "已结束",
}

// BuildSnapshot 从 GameState 构建客户端快照。
func BuildSnapshot(g *game.GameState) *Snapshot {
	s := &Snapshot{
		阶段:    phaseNames[g.Phase],
		腿:     g.Leg,
		当前玩家:  g.Current,
		金字塔剩余: len(g.Pyramid.Remaining),
	}
	// 玩家
	for _, p := range g.Players {
		ps := PlayerSnap{名字: p.Name, 金币: p.Coins, 腿部牌: len(p.LegTickets)}
		for _, c := range game.RacingColors {
			if p.WinnerCards[c] {
				ps.冠军牌剩 = append(ps.冠军牌剩, game.ColorName[c])
			}
			if p.LoserCards[c] {
				ps.垫底牌剩 = append(ps.垫底牌剩, game.ColorName[c])
			}
		}
		s.玩家 = append(s.玩家, ps)
	}
	// 赛道（只输出有骆驼的格）
	for i := 1; i <= game.TrackLen; i++ {
		if len(g.Board.Spaces[i]) > 0 {
			names := make([]string, len(g.Board.Spaces[i]))
			for j, c := range g.Board.Spaces[i] {
				names[j] = game.ColorName[c]
			}
			s.赛道 = append(s.赛道, SpaceSnap{格号: i, 骆驼: names})
		}
	}
	// 终点
	for _, c := range g.Board.Finish {
		s.终点 = append(s.终点, game.ColorName[c])
	}
	// 板块
	for pos, t := range g.Tiles {
		s.板块 = append(s.板块, TileSnap{位置: pos, 类型: game.TileKindName[t.Kind], 主人: t.Owner})
	}
	// 金字塔剩余已设
	// 腿部下注牌
	for _, c := range game.RacingColors {
		tickets := g.LegBets[c]
		lb := LegBetSnap{颜色: game.ColorName[c], 剩余: len(tickets)}
		if len(tickets) > 0 {
			lb.顶牌面值 = tickets[0].Value
		}
		s.腿部下注牌 = append(s.腿部下注牌, lb)
	}
	// 排名
	for _, c := range g.Board.Ranking() {
		s.排名 = append(s.排名, game.ColorName[c])
	}
	return s
}
```

- [ ] **Step 6: 运行测试确认通过**

Run: `go test ./internal/protocol/ -v`
Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add internal/protocol/
git commit -m "feat(protocol): C2S/S2C 消息定义与状态快照构建"
```

---

### Task 2: 房间管理与回合调度（internal/room）

**Files:**
- Create: `internal/room/room.go`
- Test: `internal/room/room_test.go`

**Interfaces:**
- Consumes: `game.*`, `protocol.*`
- Produces:
  - `type PlayerConn interface { Send(msg protocol.S2CMsg); Close() }`
  - `type Seat struct { Name string; Token string; Conn PlayerConn; Online bool }`
  - `type Room struct` —— 管理席位、GameState、RNG、托管
  - `func NewRoom() *Room`
  - `func (r *Room) Join(name string, token string, conn PlayerConn) (seatIdx int, returnToken string, err error)` —— 加入或重连
  - `func (r *Room) StartGame() error` —— 房主开始
  - `func (r *Room) HandleAction(seatIdx int, msg protocol.C2SMsg) error` —— 分发动作
  - `func (r *Room) Disconnect(seatIdx int)` —— 标记离线
  - `func (r *Room) BroadcastState(events []game.Event)` —— 广播快照+事件给所有在线
  - `func (r *Room) BroadcastLobby()` —— 广播大厅状态
  - 托管: `autopilotTimeout` 常量（15秒）；掉线玩家到回合自动掷骰

- [ ] **Step 1: 写测试 `room_test.go`**

```go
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
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/room/ -v`
Expected: FAIL（包不存在）。

- [ ] **Step 3: 实现 `room.go`**

```go
package room

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"sync"
	"time"

	"camelup/internal/game"
	"camelup/internal/protocol"
)

const (
	MaxPlayers       = 8
	AutopilotTimeout = 15 * time.Second
)

// PlayerConn 玩家连接抽象。
type PlayerConn interface {
	Send(msg protocol.S2CMsg)
	Close()
}

// Seat 席位。
type Seat struct {
	Name   string
	Token  string
	Conn   PlayerConn
	Online bool
}

// Room 单一固定房间。
type Room struct {
	mu    sync.Mutex
	seats []*Seat
	game  *game.GameState
	rng   game.RNG
	timer *time.Timer
}

// NewRoom 创建房间。
func NewRoom() *Room {
	return &Room{
		rng: game.NewRNG(time.Now().UnixNano()),
	}
}

func generateToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Join 加入房间或带 token 重连。
func (r *Room) Join(name, token string, conn PlayerConn) (seatIdx int, returnToken string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// 重连
	if token != "" {
		for i, s := range r.seats {
			if s.Token == token {
				s.Conn = conn
				s.Online = true
				slog.Info("玩家重连", "玩家", s.Name, "席位", i)
				r.broadcastLobbyLocked()
				return i, token, nil
			}
		}
		return 0, "", errors.New("无效 token，无法重连")
	}

	// 新加入
	if len(r.seats) >= MaxPlayers {
		return 0, "", errors.New("房间已满（最多 8 人）")
	}
	if r.game != nil && r.game.Phase != game.PhaseLobby {
		return 0, "", errors.New("对局已开始，无法加入")
	}
	tok := generateToken()
	seat := &Seat{Name: name, Token: tok, Conn: conn, Online: true}
	r.seats = append(r.seats, seat)
	idx := len(r.seats) - 1
	slog.Info("玩家加入", "玩家", name, "席位", idx)
	r.broadcastLobbyLocked()
	return idx, tok, nil
}

// Disconnect 标记离线。
func (r *Room) Disconnect(seatIdx int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if seatIdx < len(r.seats) {
		r.seats[seatIdx].Online = false
		slog.Info("玩家断线", "玩家", r.seats[seatIdx].Name, "席位", seatIdx)
	}
}

// StartGame 房主开始对局。
func (r *Room) StartGame() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.seats) < 2 {
		return errors.New("至少需要 2 名玩家")
	}
	names := make([]string, len(r.seats))
	for i, s := range r.seats {
		names[i] = s.Name
	}
	r.game = game.NewGame(names)
	events, err := r.game.Start(r.rng)
	if err != nil {
		return err
	}
	slog.Info("对局开始", "玩家数", len(r.seats))
	r.broadcastStateLocked(events)
	r.resetAutopilotLocked()
	return nil
}

// HandleAction 处理玩家动作。
func (r *Room) HandleAction(seatIdx int, msg protocol.C2SMsg) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.game == nil || r.game.Phase != game.PhasePlaying {
		return errors.New("对局未在进行中")
	}

	action, err := r.buildAction(seatIdx, msg)
	if err != nil {
		return err
	}
	events, err := r.game.Apply(action, r.rng)
	if err != nil {
		return err
	}
	for _, e := range events {
		slog.Info("游戏事件", "描述", e.Desc)
	}
	r.broadcastStateLocked(events)
	r.resetAutopilotLocked()
	return nil
}

func (r *Room) buildAction(seatIdx int, msg protocol.C2SMsg) (game.Action, error) {
	a := game.Action{Player: seatIdx}
	switch msg.Type {
	case protocol.C2SRoll:
		a.Type = game.ActRoll
	case protocol.C2SLegBet:
		c, ok := colorFromName(msg.颜色)
		if !ok {
			return a, errors.New("未知颜色: " + msg.颜色)
		}
		a.Type = game.ActLegBet
		a.Color = c
	case protocol.C2SPlaceTile:
		a.Type = game.ActPlaceTile
		a.Space = msg.位置
		switch msg.板块类型 {
		case "加速":
			a.TileKind = game.Oasis
		case "减速":
			a.TileKind = game.Mirage
		default:
			return a, errors.New("未知板块类型: " + msg.板块类型)
		}
	case protocol.C2SWinnerBet:
		c, ok := colorFromName(msg.颜色)
		if !ok {
			return a, errors.New("未知颜色: " + msg.颜色)
		}
		a.Type = game.ActWinnerBet
		a.Color = c
	case protocol.C2SLoserBet:
		c, ok := colorFromName(msg.颜色)
		if !ok {
			return a, errors.New("未知颜色: " + msg.颜色)
		}
		a.Type = game.ActLoserBet
		a.Color = c
	default:
		return a, errors.New("未知动作类型: " + msg.Type)
	}
	return a, nil
}

func colorFromName(name string) (game.Color, bool) {
	for c, n := range game.ColorName {
		if n == name {
			return c, true
		}
	}
	return 0, false
}

// BroadcastState 广播快照+事件给所有在线玩家。
func (r *Room) BroadcastState(events []game.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.broadcastStateLocked(events)
}

func (r *Room) broadcastStateLocked(events []game.Event) {
	snap := protocol.BuildSnapshot(r.game)
	msg := protocol.S2CMsg{
		Type: protocol.S2CSnapshot,
		快照:   snap,
		事件:   events,
	}
	for _, s := range r.seats {
		if s.Online && s.Conn != nil {
			s.Conn.Send(msg)
		}
	}
}

// BroadcastLobby 广播大厅状态。
func (r *Room) BroadcastLobby() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.broadcastLobbyLocked()
}

func (r *Room) broadcastLobbyLocked() {
	names := make([]string, len(r.seats))
	for i, s := range r.seats {
		names[i] = s.Name
	}
	msg := protocol.S2CMsg{Type: protocol.S2CLobby, 玩家列表: names}
	for _, s := range r.seats {
		if s.Online && s.Conn != nil {
			s.Conn.Send(msg)
		}
	}
}

func (r *Room) resetAutopilotLocked() {
	if r.timer != nil {
		r.timer.Stop()
	}
	if r.game == nil || r.game.Phase != game.PhasePlaying {
		return
	}
	cur := r.game.Current
	if !r.seats[cur].Online {
		// 掉线玩家立即托管
		go r.autopilot(cur)
		return
	}
	r.timer = time.AfterFunc(AutopilotTimeout, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.game != nil && r.game.Phase == game.PhasePlaying && r.game.Current == cur && !r.seats[cur].Online {
			r.doAutopilot(cur)
		}
	})
}

func (r *Room) autopilot(seatIdx int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.game != nil && r.game.Phase == game.PhasePlaying && r.game.Current == seatIdx {
		r.doAutopilot(seatIdx)
	}
}

func (r *Room) doAutopilot(seatIdx int) {
	action := game.Action{Type: game.ActRoll, Player: seatIdx}
	events, err := r.game.Apply(action, r.rng)
	if err != nil {
		slog.Error("托管执行失败", "玩家", seatIdx, "错误", err)
		return
	}
	slog.Info("托管执行", "玩家", r.seats[seatIdx].Name, "动作", "掷骰子")
	r.broadcastStateLocked(events)
	r.resetAutopilotLocked()
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/room/ -v -count=1`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/room/
git commit -m "feat(room): 房间管理、席位、回合调度与托管逻辑"
```

---

### Task 3: WebSocket 连接管理（internal/ws）

**Files:**
- Create: `internal/ws/handler.go`
- Test: `internal/ws/handler_test.go`

**Interfaces:**
- Consumes: `room.Room`, `room.PlayerConn`, `protocol.ParseC2S`, `protocol.S2CMsg`, `protocol.C2SJoin`, `protocol.C2SStart`
- Produces:
  - `type Conn struct` —— 实现 `room.PlayerConn`，封装 `*websocket.Conn`
  - `func (c *Conn) Send(msg protocol.S2CMsg)`
  - `func (c *Conn) Close()`
  - `func Handler(r *room.Room) http.HandlerFunc` —— HTTP→WS 升级，进入读循环，分发给 Room

- [ ] **Step 1: 写测试 `handler_test.go`**

```go
package ws

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"camelup/internal/protocol"
	"camelup/internal/room"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

func TestWSJoinAndReceiveLobby(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(Handler(r))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	url := "ws" + srv.URL[4:] // http→ws
	c, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer c.CloseNow()

	// 发加入
	join := protocol.C2SMsg{Type: protocol.C2SJoin, 昵称: "甲"}
	if err := wsjson.Write(ctx, c, join); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	// 收大厅
	var msg protocol.S2CMsg
	if err := wsjson.Read(ctx, c, &msg); err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	if msg.Type != protocol.S2CLobby {
		t.Fatalf("应收到大厅消息，得到 %s", msg.Type)
	}
	if len(msg.玩家列表) != 1 || msg.玩家列表[0] != "甲" {
		t.Fatalf("玩家列表不对: %v", msg.玩家列表)
	}
}
```

- [ ] **Step 2: 添加 websocket 依赖并运行测试确认失败**

Run:
```bash
go get nhooyr.io/websocket@latest
go test ./internal/ws/ -v
```
Expected: FAIL（Handler 未定义）。

- [ ] **Step 3: 实现 `handler.go`**

```go
package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"

	"camelup/internal/protocol"
	"camelup/internal/room"

	"nhooyr.io/websocket"
)

// Conn 封装 WebSocket 连接，实现 room.PlayerConn。
type Conn struct {
	ws     *websocket.Conn
	mu     sync.Mutex
	closed bool
}

// Send 向客户端发送消息。
func (c *Conn) Send(msg protocol.S2CMsg) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	data, err := msg.Marshal()
	if err != nil {
		slog.Error("序列化失败", "错误", err)
		return
	}
	ctx := context.Background()
	if err := c.ws.Write(ctx, websocket.MessageText, data); err != nil {
		slog.Error("发送失败", "错误", err)
	}
}

// Close 关闭连接。
func (c *Conn) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		c.ws.Close(websocket.StatusNormalClosure, "")
	}
}

// Handler 返回 HTTP 处理函数，升级为 WebSocket 后进入读循环。
func Handler(r *room.Room) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		ws, err := websocket.Accept(w, req, &websocket.AcceptOptions{
			InsecureSkipVerify: true,
		})
		if err != nil {
			slog.Error("WebSocket 升级失败", "错误", err)
			return
		}
		conn := &Conn{ws: ws}
		seatIdx := -1

		defer func() {
			conn.Close()
			if seatIdx >= 0 {
				r.Disconnect(seatIdx)
			}
		}()

		ctx := req.Context()
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				if websocket.CloseStatus(err) != -1 || ctx.Err() != nil {
					slog.Info("连接关闭", "席位", seatIdx)
				} else {
					slog.Error("读取失败", "错误", err)
				}
				return
			}
			msg, err := protocol.ParseC2S(data)
			if err != nil {
				sendError(conn, "消息格式错误: "+err.Error())
				continue
			}
			switch msg.Type {
			case protocol.C2SJoin:
				idx, tok, err := r.Join(msg.昵称, msg.Token, conn)
				if err != nil {
					sendError(conn, err.Error())
					continue
				}
				seatIdx = idx
				// 发 token 给客户端
				conn.Send(protocol.S2CMsg{
					Type:  "token",
					错误:   tok,
				})
			case protocol.C2SStart:
				if seatIdx != 0 {
					sendError(conn, "只有房主可以开始游戏")
					continue
				}
				if err := r.StartGame(); err != nil {
					sendError(conn, err.Error())
				}
			default:
				if seatIdx < 0 {
					sendError(conn, "请先加入房间")
					continue
				}
				if err := r.HandleAction(seatIdx, msg); err != nil {
					sendError(conn, err.Error())
				}
			}
		}
	}
}

func sendError(conn *Conn, msg string) {
	conn.Send(protocol.S2CMsg{Type: protocol.S2CError, 错误: msg})
}

// 确保 Conn 实现 room.PlayerConn（编译时检查）。
var _ room.PlayerConn = (*Conn)(nil)

// 让 json 静默 import（wsjson 内部用）。
var _ = json.Marshal
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/ws/ -v -count=1`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/ws/
git commit -m "feat(ws): WebSocket 连接管理与读写循环"
```

---

### Task 4: HTTP 入口与服务启动（cmd/server）

**Files:**
- Create: `cmd/server/main.go`

**Interfaces:**
- Consumes: `room.NewRoom`, `ws.Handler`
- Produces: 可执行程序，监听 `:8080`（可通过 `-addr` flag 自定义），路由 `/ws` → WebSocket handler

- [ ] **Step 1: 实现 `cmd/server/main.go`**

```go
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"

	"camelup/internal/room"
	"camelup/internal/ws"
)

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	r := room.NewRoom()
	http.HandleFunc("/ws", ws.Handler(r))

	slog.Info("Camel Up 服务端启动", "地址", *addr)
	if err := http.ListenAndServe(*addr, nil); err != nil {
		slog.Error("服务端退出", "错误", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: 编译验证**

Run: `go build ./cmd/server/`
Expected: 无错误，产出 `server` 二进制。

- [ ] **Step 3: 运行验证（后台启动，curl 检查）**

```bash
./server -addr :19876 &
sleep 1
curl -s -o /dev/null -w "%{http_code}" http://localhost:19876/ws
kill %1
```
Expected: HTTP 状态码 `400`（WebSocket 升级需要正确 header，普通 HTTP GET 返回 400 表示 handler 在工作）。

- [ ] **Step 4: 运行全部测试**

Run: `go test ./... -count=1`
Expected: 全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add cmd/server/main.go
git commit -m "feat(server): HTTP 入口与 WebSocket 监听"
```

---

### Task 5: 端到端集成测试

**Files:**
- Create: `internal/integration_test.go`

**Interfaces:**
- Consumes: 全部包
- Produces: 一个完整的 2 人对局流程测试（加入→开始→掷骰→腿部下注→完赛），验证通信闭环

- [ ] **Step 1: 写集成测试**

```go
package integration_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"camelup/internal/protocol"
	"camelup/internal/room"
	"camelup/internal/ws"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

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

func send(t *testing.T, c *websocket.Conn, msg protocol.C2SMsg) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, c, msg); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
}

func recv(t *testing.T, c *websocket.Conn) protocol.S2CMsg {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("接收失败: %v", err)
	}
	var msg protocol.S2CMsg
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("反序列化失败: %v, data=%s", err, data)
	}
	return msg
}

func recvUntil(t *testing.T, c *websocket.Conn, typ string) protocol.S2CMsg {
	t.Helper()
	for i := 0; i < 20; i++ {
		msg := recv(t, c)
		if msg.Type == typ {
			return msg
		}
	}
	t.Fatalf("未收到类型 %s 的消息", typ)
	return protocol.S2CMsg{}
}

func TestFullGameFlow(t *testing.T) {
	r := room.NewRoom()
	srv := httptest.NewServer(ws.Handler(r))
	defer srv.Close()
	url := "ws" + srv.URL[4:]

	c1 := dial(t, url)
	defer c1.CloseNow()
	c2 := dial(t, url)
	defer c2.CloseNow()

	// 加入
	send(t, c1, protocol.C2SMsg{Type: protocol.C2SJoin, 昵称: "甲"})
	recvUntil(t, c1, protocol.S2CLobby)

	send(t, c2, protocol.C2SMsg{Type: protocol.C2SJoin, 昵称: "乙"})
	recvUntil(t, c2, protocol.S2CLobby)

	// 开始
	send(t, c1, protocol.C2SMsg{Type: protocol.C2SStart})
	snap1 := recvUntil(t, c1, protocol.S2CSnapshot)
	if snap1.快照 == nil {
		t.Fatal("应收到快照")
	}
	if snap1.快照.阶段 != "进行中" {
		t.Fatalf("阶段应为进行中，得到 %s", snap1.快照.阶段)
	}

	// 当前玩家掷骰
	cur := snap1.快照.当前玩家
	roller := c1
	if cur == 1 {
		roller = c2
	}
	send(t, roller, protocol.C2SMsg{Type: protocol.C2SRoll})
	snap2 := recvUntil(t, c1, protocol.S2CSnapshot)
	if snap2.快照.金字塔剩余 != 4 {
		t.Fatalf("掷骰后金字塔应剩4，得到 %d", snap2.快照.金字塔剩余)
	}

	t.Log("端到端流程验证通过")
}
```

- [ ] **Step 2: 运行测试**

Run: `go test ./internal/ -v -run TestFullGameFlow -count=1`
Expected: PASS。

- [ ] **Step 3: 运行全部测试**

Run: `go test ./... -count=1`
Expected: 全部 PASS。

- [ ] **Step 4: 提交**

```bash
git add internal/integration_test.go
git commit -m "test: 端到端集成测试（2人加入→开始→掷骰闭环）"
```

---

## Self-Review

**Spec coverage:**
- C2S/S2C 协议消息 → Task 1 ✅
- 全量快照+事件日志同步 → Task 1 BuildSnapshot + Task 2 broadcastState ✅
- 单一固定房间 → Task 2 NewRoom (单例) ✅
- 2-8 人 + 房主开始 → Task 2 Join(max8)/StartGame ✅
- 断线托管（自动掷骰）→ Task 2 autopilot ✅
- session token 重连 → Task 2 Join(token) ✅
- WebSocket 连接管理 → Task 3 ✅
- HTTP 入口 → Task 4 ✅
- 端到端验证 → Task 5 ✅
- 中文日志 → slog.Info 中文 + Event.Desc 复用 ✅

**Placeholder scan:** 无 TBD/TODO。每步含完整代码。

**Type consistency:**
- `room.PlayerConn` interface 与 `ws.Conn` 实现匹配（`Send(S2CMsg)` + `Close()`）
- `protocol.C2SMsg`/`S2CMsg` 在 room 和 ws 包间一致使用
- `game.Action` 由 `room.buildAction` 从 `protocol.C2SMsg` 构建，字段映射正确
