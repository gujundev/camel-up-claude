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
		c, ok := colorFromName(msg.Color())
		if !ok {
			return a, errors.New("未知颜色: " + msg.Color())
		}
		a.Type = game.ActLegBet
		a.Color = c
	case protocol.C2SPlaceTile:
		a.Type = game.ActPlaceTile
		a.Space = msg.Position()
		switch msg.TileType() {
		case "加速":
			a.TileKind = game.Oasis
		case "减速":
			a.TileKind = game.Mirage
		default:
			return a, errors.New("未知板块类型: " + msg.TileType())
		}
	case protocol.C2SWinnerBet:
		c, ok := colorFromName(msg.Color())
		if !ok {
			return a, errors.New("未知颜色: " + msg.Color())
		}
		a.Type = game.ActWinnerBet
		a.Color = c
	case protocol.C2SLoserBet:
		c, ok := colorFromName(msg.Color())
		if !ok {
			return a, errors.New("未知颜色: " + msg.Color())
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
	msg := protocol.NewSnapshotMsg(snap, events)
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
	msg := protocol.NewLobbyMsg(names)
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
	if r.game != nil && r.game.Phase == game.PhasePlaying && r.game.Current == seatIdx && !r.seats[seatIdx].Online {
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
