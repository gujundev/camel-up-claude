package game

type ActionType string

const (
	ActRoll      ActionType = "掷骰子"
	ActLegBet    ActionType = "腿部下注"
	ActPlaceTile ActionType = "放置板块"
	ActWinnerBet ActionType = "冠军下注"
	ActLoserBet  ActionType = "垫底下注"
)

// Action 一次玩家意图。
type Action struct {
	Type     ActionType
	Player   int
	Color    Color    // 用于下注
	Space    int      // 用于放置板块
	TileKind TileKind // 用于放置板块
}
