package protocol

import (
	"encoding/json"

	"camelup/internal/game"
)

// PlayerSnap 玩家快照。
//
// 中文字段名在包内可直接访问（下方 BuildSnapshot 即如此），但由于中文
// 字符不属于 Unicode 大写字母类别，这些字段对 encoding/json 反射而言是
// "未导出"的。因此每个快照类型都实现了 MarshalJSON，通过一个 ASCII 字段
// 名 + 中文 tag 的镜像结构来完成正确的 JSON 输出。
type PlayerSnap struct {
	名字   string
	金币   int
	腿部牌  int
	冠军牌剩 []string
	垫底牌剩 []string
}

type playerSnapWire struct {
	Name       string   `json:"名字"`
	Coins      int      `json:"金币"`
	LegTickets int      `json:"腿部牌数"`
	WinnerLeft []string `json:"冠军牌剩余"`
	LoserLeft  []string `json:"垫底牌剩余"`
}

// MarshalJSON 实现 json.Marshaler。
func (p PlayerSnap) MarshalJSON() ([]byte, error) {
	return json.Marshal(playerSnapWire{
		Name:       p.名字,
		Coins:      p.金币,
		LegTickets: p.腿部牌,
		WinnerLeft: p.冠军牌剩,
		LoserLeft:  p.垫底牌剩,
	})
}

// SpaceSnap 一个赛道格的骆驼叠序。
type SpaceSnap struct {
	格号 int
	骆驼 []string
}

type spaceSnapWire struct {
	Space  int      `json:"格号"`
	Camels []string `json:"骆驼"`
}

// MarshalJSON 实现 json.Marshaler。
func (s SpaceSnap) MarshalJSON() ([]byte, error) {
	return json.Marshal(spaceSnapWire{Space: s.格号, Camels: s.骆驼})
}

// TileSnap 板块快照。
type TileSnap struct {
	位置 int
	类型 string
	主人 int
}

type tileSnapWire struct {
	Pos   int    `json:"位置"`
	Kind  string `json:"类型"`
	Owner int    `json:"主人"`
}

// MarshalJSON 实现 json.Marshaler。
func (t TileSnap) MarshalJSON() ([]byte, error) {
	return json.Marshal(tileSnapWire{Pos: t.位置, Kind: t.类型, Owner: t.主人})
}

// LegBetSnap 腿部下注牌余量。
type LegBetSnap struct {
	颜色   string
	剩余   int
	顶牌面值 int
}

type legBetSnapWire struct {
	Color string `json:"颜色"`
	Left  int    `json:"剩余"`
	Top   int    `json:"顶牌面值"`
}

// MarshalJSON 实现 json.Marshaler。
func (l LegBetSnap) MarshalJSON() ([]byte, error) {
	return json.Marshal(legBetSnapWire{Color: l.颜色, Left: l.剩余, Top: l.顶牌面值})
}

// Snapshot 客户端可渲染的完整状态 DTO。
type Snapshot struct {
	阶段    string
	腿     int
	当前玩家  int
	玩家    []PlayerSnap
	赛道    []SpaceSnap
	终点    []string
	板块    []TileSnap
	金字塔剩余 int
	腿部下注牌 []LegBetSnap
	排名    []string
}

type snapshotWire struct {
	Phase       string       `json:"阶段"`
	Leg         int          `json:"腿"`
	Current     int          `json:"当前玩家"`
	Players     []PlayerSnap `json:"玩家"`
	Track       []SpaceSnap  `json:"赛道"`
	Finish      []string     `json:"终点"`
	Tiles       []TileSnap   `json:"板块"`
	PyramidLeft int          `json:"金字塔剩余"`
	LegBets     []LegBetSnap `json:"腿部下注牌"`
	Ranking     []string     `json:"排名"`
}

// MarshalJSON 实现 json.Marshaler。
func (s Snapshot) MarshalJSON() ([]byte, error) {
	return json.Marshal(snapshotWire{
		Phase:       s.阶段,
		Leg:         s.腿,
		Current:     s.当前玩家,
		Players:     s.玩家,
		Track:       s.赛道,
		Finish:      s.终点,
		Tiles:       s.板块,
		PyramidLeft: s.金字塔剩余,
		LegBets:     s.腿部下注牌,
		Ranking:     s.排名,
	})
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
