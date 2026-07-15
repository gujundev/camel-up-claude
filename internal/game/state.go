package game

// Tile 场上一个板块。
type Tile struct {
	Owner int
	Kind  TileKind
}

// LegBetTicket 腿部下注牌。
type LegBetTicket struct {
	Color Color
	Value int
}

// OverallBet 整局下注（冠军/垫底堆中的一张）。
type OverallBet struct {
	Player int
	Color  Color
}

// Board 赛道。Spaces[1..16] 每格是一叠骆驼，下标 0 未用；切片下标小=底、大=顶。
// Finish 为越过终点的骆驼堆，同样 底→顶；整体领先于第 16 格。
type Board struct {
	Spaces [TrackLen + 1][]Color
	Finish []Color
}

// Pyramid 金字塔骰子袋，Remaining 为本腿尚未掷出的颜色。
type Pyramid struct {
	Remaining []Color
}

// Player 玩家。
type Player struct {
	Name        string
	Coins       int
	LegTickets  []LegBetTicket
	WinnerCards map[Color]bool // 尚可用于冠军下注的颜色牌
	LoserCards  map[Color]bool // 尚可用于垫底下注的颜色牌
}

// Phase 对局阶段。
type Phase int

const (
	PhaseLobby Phase = iota
	PhasePlaying
	PhaseFinished
)

// GameState 完整权威状态。
type GameState struct {
	Phase       Phase
	Board       Board
	Tiles       map[int]Tile
	Pyramid     Pyramid
	Players     []*Player
	LegBets     map[Color][]LegBetTicket
	WinnerStack []OverallBet
	LoserStack  []OverallBet
	Current     int
	Leg         int
}

// legTicketValues 腿部下注牌面值，从顶到底取。
var legTicketValues = []int{5, 3, 2, 2}

func newLegBets() map[Color][]LegBetTicket {
	m := make(map[Color][]LegBetTicket, len(RacingColors))
	for _, c := range RacingColors {
		ts := make([]LegBetTicket, 0, len(legTicketValues))
		for _, v := range legTicketValues {
			ts = append(ts, LegBetTicket{Color: c, Value: v})
		}
		m[c] = ts
	}
	return m
}

func freshPyramid() Pyramid {
	r := make([]Color, len(RacingColors))
	copy(r, RacingColors)
	return Pyramid{Remaining: r}
}

// NewGame 创建等待开始的对局。骆驼尚未布置到赛道。
func NewGame(names []string) *GameState {
	ps := make([]*Player, len(names))
	for i, n := range names {
		ps[i] = &Player{
			Name:        n,
			WinnerCards: allColorSet(),
			LoserCards:  allColorSet(),
		}
	}
	return &GameState{
		Phase:   PhaseLobby,
		Tiles:   map[int]Tile{},
		Pyramid: freshPyramid(),
		Players: ps,
		LegBets: newLegBets(),
	}
}

func allColorSet() map[Color]bool {
	m := make(map[Color]bool, len(RacingColors))
	for _, c := range RacingColors {
		m[c] = true
	}
	return m
}
