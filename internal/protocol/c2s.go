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
//
// 注意：Go 的导出规则要求标识符首字符为 Unicode 大写字母（Lu 类），
// 中文字符不属于该类别，因此以中文命名的字段是"未导出"的——包内可直接
// 访问，但 encoding/json 的反射无法识别它们。为此我们用 c2sWire 作为
// JSON 编解码的镜像结构（ASCII 字段名 + 中文 tag），ParseC2S 内部转换。
type C2SMsg struct {
	Type   string
	昵称     string
	Token  string
	颜色     string
	位置     int
	板块类型   string
}

// c2sWire 与 C2SMsg 对应的 JSON 编解码镜像（字段需可导出）。
type c2sWire struct {
	Type  string `json:"type"`
	Nick  string `json:"昵称,omitempty"`
	Token string `json:"token,omitempty"`
	Color string `json:"颜色,omitempty"`
	Pos   int    `json:"位置,omitempty"`
	Tile  string `json:"板块类型,omitempty"`
}

// Nick 返回昵称字段（供包外访问未导出的中文字段）。
func (m C2SMsg) Nick() string { return m.昵称 }

// Color 返回颜色字段。
func (m C2SMsg) Color() string { return m.颜色 }

// Position 返回位置字段。
func (m C2SMsg) Position() int { return m.位置 }

// TileType 返回板块类型字段。
func (m C2SMsg) TileType() string { return m.板块类型 }

// ParseC2S 解析客户端 JSON 消息。
func ParseC2S(data []byte) (C2SMsg, error) {
	var w c2sWire
	if err := json.Unmarshal(data, &w); err != nil {
		return C2SMsg{}, err
	}
	return C2SMsg{
		Type:  w.Type,
		昵称:    w.Nick,
		Token: w.Token,
		颜色:    w.Color,
		位置:    w.Pos,
		板块类型:  w.Tile,
	}, nil
}
