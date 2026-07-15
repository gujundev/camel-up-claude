package game

// EventType 原子事件类型。
type EventType string

const (
	EvRoll      EventType = "掷骰"
	EvMove      EventType = "移动"
	EvTile      EventType = "触发板块"
	EvPlaceTile EventType = "放置板块"
	EvLegBet    EventType = "腿部下注"
	EvOverall   EventType = "整局下注"
	EvLegEnd    EventType = "结腿"
	EvPayout    EventType = "发钱"
	EvRaceEnd   EventType = "赛程结束"
	EvTurn      EventType = "回合"
)

// Event 一条原子事件：中文描述 + 结构化字段。既是日志源，也是动画驱动源。
type Event struct {
	Type EventType      `json:"类型"`
	Desc string         `json:"描述"`
	Data map[string]any `json:"数据,omitempty"`
}

func ev(t EventType, desc string, data map[string]any) Event {
	return Event{Type: t, Desc: desc, Data: data}
}
