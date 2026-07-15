package game

// Color 骆驼颜色。
type Color int

const (
	Red Color = iota
	Yellow
	Green
	Blue
	Purple
)

// ColorName 颜色中文名。
var ColorName = map[Color]string{
	Red: "红", Yellow: "黄", Green: "绿", Blue: "蓝", Purple: "紫",
}

// RacingColors 参赛的 5 色骆驼，固定顺序。
var RacingColors = []Color{Red, Yellow, Green, Blue, Purple}

// TrackLen 赛道格数；越过第 16 格即完赛。
const TrackLen = 16

// TileKind 沙漠观众板块类型。
type TileKind int

const (
	Oasis  TileKind = iota // 加速 +1
	Mirage                 // 减速 -1
)

// TileKindName 板块类型中文名。
var TileKindName = map[TileKind]string{Oasis: "加速", Mirage: "减速"}
