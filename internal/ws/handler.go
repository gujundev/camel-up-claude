// Package ws 负责 HTTP→WebSocket 升级、连接生命周期管理，以及将客户端
// 消息读循环分发给 Room 处理。
package ws

import (
	"context"
	"log/slog"
	"net/http"
	"sync"

	"camelup/internal/protocol"
	"camelup/internal/room"

	"nhooyr.io/websocket"
)

// Conn 封装一个 WebSocket 连接，实现 room.PlayerConn。
// Send 通过互斥锁保证并发安全（Room 可能从多个 goroutine 广播）。
type Conn struct {
	ws     *websocket.Conn
	mu     sync.Mutex
	closed bool
}

// 确保 Conn 实现 room.PlayerConn（编译期检查）。
var _ room.PlayerConn = (*Conn)(nil)

// Send 向客户端发送一条消息。若连接已关闭或发送失败，仅记录日志。
func (c *Conn) Send(msg protocol.S2CMsg) {
	data, err := msg.Marshal()
	if err != nil {
		slog.Error("消息序列化失败", "错误", err)
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if err := c.ws.Write(context.Background(), websocket.MessageText, data); err != nil {
		slog.Error("发送消息失败", "错误", err)
	}
}

// Close 关闭底层连接（幂等）。
func (c *Conn) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	c.ws.Close(websocket.StatusNormalClosure, "")
}

// sendError 向连接发送一条错误消息。
func sendError(conn *Conn, errMsg string) {
	conn.Send(protocol.NewErrorMsg(errMsg))
}

// sendToken 向刚加入/重连成功的客户端发送 token。
// S2CMsg 目前没有专门的 token 字段，NewErrorMsg 构造的“错误”字段本质上
// 只是个字符串载体，这里复用它来承载 token 值，Type 单独覆盖为 "token"
// 以便客户端区分。
func sendToken(conn *Conn, token string) {
	msg := protocol.NewErrorMsg(token)
	msg.Type = "token"
	conn.Send(msg)
}

// Handler 返回一个 http.HandlerFunc：将连接升级为 WebSocket 后进入读循环，
// 解析客户端消息并分发给 Room。
func Handler(r *room.Room) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		wsConn, err := websocket.Accept(w, req, &websocket.AcceptOptions{
			InsecureSkipVerify: true,
		})
		if err != nil {
			slog.Error("WebSocket 升级失败", "错误", err)
			return
		}

		conn := &Conn{ws: wsConn}
		seatIdx := -1

		defer func() {
			conn.Close()
			if seatIdx >= 0 {
				r.Disconnect(seatIdx)
			}
		}()

		ctx := req.Context()
		for {
			_, data, err := wsConn.Read(ctx)
			if err != nil {
				logReadClose(err, ctx, seatIdx)
				return
			}

			msg, err := protocol.ParseC2S(data)
			if err != nil {
				sendError(conn, "消息格式错误: "+err.Error())
				continue
			}

			seatIdx = dispatch(r, conn, seatIdx, msg)
		}
	}
}

// dispatch 处理单条已解析的客户端消息，返回更新后的席位号
// （加入/重连成功前为 -1）。
func dispatch(r *room.Room, conn *Conn, seatIdx int, msg protocol.C2SMsg) int {
	switch msg.Type {
	case protocol.C2SJoin:
		idx, tok, err := r.Join(msg.Nick(), msg.Token, conn)
		if err != nil {
			sendError(conn, err.Error())
			return seatIdx
		}
		sendToken(conn, tok)
		return idx

	case protocol.C2SStart:
		if seatIdx != 0 {
			sendError(conn, "只有房主可以开始游戏")
			return seatIdx
		}
		if err := r.StartGame(); err != nil {
			sendError(conn, err.Error())
		}
		return seatIdx

	default:
		if seatIdx < 0 {
			sendError(conn, "请先加入房间")
			return seatIdx
		}
		if err := r.HandleAction(seatIdx, msg); err != nil {
			sendError(conn, err.Error())
		}
		return seatIdx
	}
}

// logReadClose 根据错误原因记录连接关闭日志。
func logReadClose(err error, ctx context.Context, seatIdx int) {
	if websocket.CloseStatus(err) != -1 || ctx.Err() != nil {
		slog.Info("连接关闭", "席位", seatIdx)
		return
	}
	slog.Error("读取消息失败", "席位", seatIdx, "错误", err)
}
