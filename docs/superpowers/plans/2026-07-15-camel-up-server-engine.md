# 计划 A —— Camel Up 规则引擎 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 用纯 Go 实现 Camel Up 基础版全规则的权威引擎（`internal/game`），无任何网络依赖，全部规则由表驱动单元测试覆盖。

**Architecture:** 单一包 `internal/game`，纯函数式状态机。核心入口是 `Apply(state, action) ([]Event, error)`：校验合法性 → 变更状态 → 产出中文原子事件序列 → 推进回合 → 探测结腿/赛程结束并追加结算事件。随机性通过 `RNG` 接口注入，测试用确定性假实现。

**Tech Stack:** Go 1.22+，标准库 `testing`，无第三方依赖。

## Global Constraints

- Go 版本 ≥ 1.22；module 名 `camelup`。
- `internal/game` **禁止**引入任何第三方依赖，也不 import 网络/JSON 之外的东西（`encoding/json` 仅用于 `Event.Data`，允许）。
- **不使用中文标识符**（避免工具链风险）；常量用 ASCII 名，中文经 name map 映射。
- 所有面向用户的字符串与 `Event.Desc` 一律中文。
- 骆驼固定 5 色：`Red 红 / Yellow 黄 / Green 绿 / Blue 蓝 / Purple 紫`。
- 赛道长度 `TrackLen = 16`；越过第 16 格即完赛。
- 腿部下注牌面值（从顶到底取）：`[]int{5, 3, 2, 2}`。
- 整局下注支付序列：`[]int{8, 5, 3, 2}`，其后每张正确牌 `1`；错误牌 `-1`。
- 掷骰action给玩家 `+1` 币（金字塔票即时结算简化）。
- 每个任务结束后立即 `git commit`。

---

### Task 1: 项目脚手架与核心数据结构

**Files:**
- Create: `go.mod`
- Create: `internal/game/color.go`
- Create: `internal/game/event.go`
- Create: `internal/game/state.go`
- Test: `internal/game/state_test.go`

**Interfaces:**
- Consumes: 无
- Produces（后续所有任务依赖这些定义，签名不可变）：
  - `type Color int`；常量 `Red, Yellow, Green, Blue, Purple Color`
  - `var ColorName map[Color]string`；`var RacingColors []Color`
  - `const TrackLen = 16`
  - `type TileKind int`；常量 `Oasis, Mirage TileKind`；`var TileKindName map[TileKind]string`
  - `type Tile struct { Owner int; Kind TileKind }`
  - `type LegBetTicket struct { Color Color; Value int }`
  - `type Board struct { Spaces [TrackLen+1][]Color; Finish []Color }`
  - `type Pyramid struct { Remaining []Color }`
  - `type Player struct { Name string; Coins int; LegTickets []LegBetTicket; WinnerCards map[Color]bool; LoserCards map[Color]bool }`
  - `type Phase int`；常量 `PhaseLobby, PhasePlaying, PhaseFinished Phase`
  - `type GameState struct { Phase Phase; Board Board; Tiles map[int]Tile; Pyramid Pyramid; Players []*Player; LegBets map[Color][]LegBetTicket; WinnerStack, LoserStack []OverallBet; Current int; Leg int }`
  - `type OverallBet struct { Player int; Color Color }`
  - `type EventType string`；`type Event struct { Type EventType; Desc string; Data map[string]any }`
  - `func NewGame(names []string) *GameState`

- [ ] **Step 1: 初始化 module**

Run:
```bash
cd /Users/justin.gu/Workspace/claude/camel-up
go mod init camelup
```
Expected: 生成 `go.mod`，内容含 `module camelup` 与 `go 1.22`（或更高）。

- [ ] **Step 2: 写颜色与瓦片常量 `color.go`**

```go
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
```

- [ ] **Step 3: 写事件类型 `event.go`**

```go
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
```

- [ ] **Step 4: 写状态结构与构造 `state.go`**

```go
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
```

- [ ] **Step 5: 写测试 `state_test.go`**

```go
package game

import "testing"

func TestNewGame(t *testing.T) {
	g := NewGame([]string{"甲", "乙", "丙"})
	if g.Phase != PhaseLobby {
		t.Fatalf("新对局应处于 PhaseLobby，得到 %v", g.Phase)
	}
	if len(g.Players) != 3 {
		t.Fatalf("应有 3 名玩家，得到 %d", len(g.Players))
	}
	if got := len(g.Pyramid.Remaining); got != 5 {
		t.Fatalf("金字塔应有 5 色，得到 %d", got)
	}
	for _, c := range RacingColors {
		if got := len(g.LegBets[c]); got != 4 {
			t.Fatalf("颜色 %s 腿部下注牌应有 4 张，得到 %d", ColorName[c], got)
		}
		if g.LegBets[c][0].Value != 5 {
			t.Fatalf("颜色 %s 顶牌面值应为 5", ColorName[c])
		}
	}
	if !g.Players[0].WinnerCards[Red] || !g.Players[0].LoserCards[Purple] {
		t.Fatal("玩家应持有全部颜色的冠军/垫底牌")
	}
}
```

- [ ] **Step 6: 运行测试**

Run: `go test ./internal/game/ -run TestNewGame -v`
Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add go.mod internal/game/color.go internal/game/event.go internal/game/state.go internal/game/state_test.go
git commit -m "feat(game): 核心数据结构与对局初始化"
```

---

### Task 2: 骆驼定位与排名

**Files:**
- Create: `internal/game/ranking.go`
- Test: `internal/game/ranking_test.go`

**Interfaces:**
- Consumes: `Board`, `Color`, `TrackLen`
- Produces:
  - `func (b *Board) Locate(c Color) (space, index int, ok bool)` —— space=0 表示在 Finish 区（此时 index 为在 Finish 中的下标）；ok=false 表示尚未上场
  - `func (b *Board) Ranking() []Color` —— 领先者在前

排名规则：Finish 区整体领先于第 16 格；Finish 内顶→底为序（顶=最领先）；赛道内空间号大者领先，同格顶→底为序。

- [ ] **Step 1: 写测试 `ranking_test.go`**

```go
package game

import "testing"

func TestLocateAndRanking(t *testing.T) {
	var b Board
	// 第 3 格自底向上：红、黄；第 5 格：绿
	b.Spaces[3] = []Color{Red, Yellow}
	b.Spaces[5] = []Color{Green}
	// 蓝已完赛（Finish 顶部最领先）
	b.Finish = []Color{Blue}

	if s, i, ok := b.Locate(Yellow); !ok || s != 3 || i != 1 {
		t.Fatalf("黄应在第3格下标1，得到 s=%d i=%d ok=%v", s, i, ok)
	}
	if s, _, ok := b.Locate(Blue); !ok || s != 0 {
		t.Fatalf("蓝应在 Finish 区(space=0)，得到 s=%d ok=%v", s, ok)
	}
	if _, _, ok := b.Locate(Purple); ok {
		t.Fatal("紫尚未上场，应 ok=false")
	}

	want := []Color{Blue, Green, Yellow, Red} // 完赛蓝 > 5格绿 > 3格(顶黄,底红)
	got := b.Ranking()
	if len(got) != len(want) {
		t.Fatalf("排名长度 %d != %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("排名[%d]=%s，期望 %s", i, ColorName[got[i]], ColorName[want[i]])
		}
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/game/ -run TestLocateAndRanking -v`
Expected: FAIL（`b.Locate` / `b.Ranking` 未定义）。

- [ ] **Step 3: 实现 `ranking.go`**

```go
package game

// Locate 返回骆驼所在位置。space==0 表示在 Finish 区，index 为其在 Finish 中的下标；
// ok==false 表示尚未上场。
func (b *Board) Locate(c Color) (space, index int, ok bool) {
	for i, cc := range b.Finish {
		if cc == c {
			return 0, i, true
		}
	}
	for s := 1; s <= TrackLen; s++ {
		for i, cc := range b.Spaces[s] {
			if cc == c {
				return s, i, true
			}
		}
	}
	return 0, 0, false
}

// Ranking 返回当前名次，领先者在前。
func (b *Board) Ranking() []Color {
	out := make([]Color, 0, len(RacingColors))
	// Finish：顶→底最领先
	for i := len(b.Finish) - 1; i >= 0; i-- {
		out = append(out, b.Finish[i])
	}
	// 赛道：空间号大者领先，同格顶→底
	for s := TrackLen; s >= 1; s-- {
		stack := b.Spaces[s]
		for i := len(stack) - 1; i >= 0; i-- {
			out = append(out, stack[i])
		}
	}
	return out
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/game/ -run TestLocateAndRanking -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/game/ranking.go internal/game/ranking_test.go
git commit -m "feat(game): 骆驼定位与名次计算"
```

---

### Task 3: 金字塔骰子

**Files:**
- Create: `internal/game/pyramid.go`
- Test: `internal/game/pyramid_test.go`

**Interfaces:**
- Consumes: `Pyramid`, `Color`, `RacingColors`
- Produces:
  - `type RNG interface { Intn(n int) int }`
  - `func (p *Pyramid) Roll(rng RNG) (color Color, value int, ok bool)` —— 从 Remaining 随机取一色并移除，value ∈ [1,3]；Remaining 空时 ok=false
  - `func (p *Pyramid) Empty() bool`
  - `func (p *Pyramid) Refill()` —— 重填为全部 5 色
  - `type mathRNG struct{}` 及 `func NewRNG(seed int64) RNG`（生产用，包裹 `math/rand`）

- [ ] **Step 1: 写测试 `pyramid_test.go`**

```go
package game

import "testing"

// fakeRNG 按预设序列返回 Intn 结果，便于确定性测试。
type fakeRNG struct {
	vals []int
	i    int
}

func (f *fakeRNG) Intn(n int) int {
	v := f.vals[f.i] % n
	f.i++
	return v
}

func TestPyramidRoll(t *testing.T) {
	p := freshPyramid()
	// 第一次：选 Remaining 下标 0(红)，值 = 2(=Intn(3) 返回1 → +1)
	rng := &fakeRNG{vals: []int{0, 1}}
	c, v, ok := p.Roll(rng)
	if !ok || c != Red || v != 2 {
		t.Fatalf("期望 红/2/ok，得到 %s/%d/%v", ColorName[c], v, ok)
	}
	if len(p.Remaining) != 4 {
		t.Fatalf("掷后应剩 4 色，得到 %d", len(p.Remaining))
	}
	for _, rc := range p.Remaining {
		if rc == Red {
			t.Fatal("红应已从 Remaining 移除")
		}
	}
}

func TestPyramidEmptyAndRefill(t *testing.T) {
	p := Pyramid{Remaining: []Color{Red}}
	rng := &fakeRNG{vals: []int{0, 0}}
	p.Roll(rng)
	if !p.Empty() {
		t.Fatal("掷完最后一色后应为空")
	}
	if _, _, ok := p.Roll(rng); ok {
		t.Fatal("空金字塔再掷应 ok=false")
	}
	p.Refill()
	if len(p.Remaining) != 5 {
		t.Fatalf("重填后应有 5 色，得到 %d", len(p.Remaining))
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/game/ -run TestPyramid -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 实现 `pyramid.go`**

```go
package game

import "math/rand"

// RNG 随机源接口，便于注入确定性实现做测试。
type RNG interface {
	Intn(n int) int
}

type mathRNG struct{ r *rand.Rand }

func (m *mathRNG) Intn(n int) int { return m.r.Intn(n) }

// NewRNG 生产用随机源。
func NewRNG(seed int64) RNG { return &mathRNG{r: rand.New(rand.NewSource(seed))} }

// Empty 金字塔是否已掷空。
func (p *Pyramid) Empty() bool { return len(p.Remaining) == 0 }

// Roll 随机取一色骰子并移除，value ∈ [1,3]。空时 ok=false。
func (p *Pyramid) Roll(rng RNG) (color Color, value int, ok bool) {
	if len(p.Remaining) == 0 {
		return 0, 0, false
	}
	idx := rng.Intn(len(p.Remaining))
	color = p.Remaining[idx]
	p.Remaining = append(p.Remaining[:idx], p.Remaining[idx+1:]...)
	value = rng.Intn(3) + 1
	return color, value, true
}

// Refill 重填为全部 5 色。
func (p *Pyramid) Refill() {
	r := make([]Color, len(RacingColors))
	copy(r, RacingColors)
	p.Remaining = r
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/game/ -run TestPyramid -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/game/pyramid.go internal/game/pyramid_test.go
git commit -m "feat(game): 金字塔骰子与可注入随机源"
```

---

### Task 4: 骆驼移动与板块效果

**Files:**
- Create: `internal/game/move.go`
- Test: `internal/game/move_test.go`

**Interfaces:**
- Consumes: `Board`, `Tile`, `Color`, `TileKind`, `TrackLen`, `Event`, `ev`
- Produces:
  - `func (g *GameState) moveCamel(c Color, steps int) []Event` —— 把骆驼 c 连同其上叠层整体移动。产出 `EvMove`（含 from/to/携带数）与可能的 `EvTile`（触发板块，板块主 +1 币）。越过第 16 格进入 Finish。

移动细节（不连锁触发第二块板块）：
1. 定位 c，取其及以上叠层为一组，从源格移除。
2. `dest = src + steps`；若 `dest > TrackLen` → 入 Finish（顶部），产出移动事件后返回。
3. 查 `dest` 处板块：
   - 加速(Oasis)：最终落点 `dest+1`（可能 >16 入 Finish），整组放**顶部**；板块主 +1 币。
   - 减速(Mirage)：最终落点 `dest-1`（最小 1），整组放**底部**；板块主 +1 币。
   - 无板块：整组放 `dest` 顶部。
4. 板块效果导致的落点不再触发新板块。

- [ ] **Step 1: 写测试 `move_test.go`**

```go
package game

import "testing"

func place(g *GameState, space int, stack ...Color) { g.Board.Spaces[space] = stack }

func TestMoveCarriesStack(t *testing.T) {
	g := NewGame([]string{"甲"})
	place(g, 3, Red, Yellow) // 底红顶黄
	g.moveCamel(Red, 2)      // 红带着黄一起走到第5格
	if len(g.Board.Spaces[3]) != 0 {
		t.Fatal("第3格应清空")
	}
	got := g.Board.Spaces[5]
	if len(got) != 2 || got[0] != Red || got[1] != Yellow {
		t.Fatalf("第5格应为[红,黄]，得到 %v", got)
	}
}

func TestMoveLandsOnTopOfExisting(t *testing.T) {
	g := NewGame([]string{"甲"})
	place(g, 5, Green)
	place(g, 3, Red)
	g.moveCamel(Red, 2)
	got := g.Board.Spaces[5]
	if len(got) != 2 || got[0] != Green || got[1] != Red {
		t.Fatalf("第5格应为[绿,红]，得到 %v", got)
	}
}

func TestMoveOasisForwardAndCoin(t *testing.T) {
	g := NewGame([]string{"甲", "乙"})
	g.Tiles[5] = Tile{Owner: 1, Kind: Oasis}
	place(g, 3, Red)
	g.moveCamel(Red, 2) // 落 5 遇加速 → 最终第6格顶部
	if len(g.Board.Spaces[5]) != 0 {
		t.Fatal("第5格不应停留")
	}
	if got := g.Board.Spaces[6]; len(got) != 1 || got[0] != Red {
		t.Fatalf("第6格应为[红]，得到 %v", got)
	}
	if g.Players[1].Coins != 1 {
		t.Fatalf("板块主应 +1 币，得到 %d", g.Players[1].Coins)
	}
}

func TestMoveMirageBackwardToBottom(t *testing.T) {
	g := NewGame([]string{"甲", "乙"})
	g.Tiles[5] = Tile{Owner: 1, Kind: Mirage}
	place(g, 4, Green) // 第4格已有绿
	place(g, 3, Red)
	g.moveCamel(Red, 2) // 落 5 遇减速 → 退到第4格底部
	got := g.Board.Spaces[4]
	if len(got) != 2 || got[0] != Red || got[1] != Green {
		t.Fatalf("第4格应为[红,绿]（红在底），得到 %v", got)
	}
	if g.Players[1].Coins != 1 {
		t.Fatalf("板块主应 +1 币，得到 %d", g.Players[1].Coins)
	}
}

func TestMoveCrossFinish(t *testing.T) {
	g := NewGame([]string{"甲"})
	place(g, 15, Red)
	g.moveCamel(Red, 3) // 越过第16格
	if len(g.Board.Finish) != 1 || g.Board.Finish[0] != Red {
		t.Fatalf("红应进入 Finish，得到 %v", g.Board.Finish)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/game/ -run TestMove -v`
Expected: FAIL（`moveCamel` 未定义）。

- [ ] **Step 3: 实现 `move.go`**

```go
package game

// moveCamel 将骆驼 c 连同其上叠层整体移动 steps 格，处理板块效果与完赛。
func (g *GameState) moveCamel(c Color, steps int) []Event {
	src, idx, ok := g.Board.Locate(c)
	if !ok || src == 0 {
		return nil // 未上场或已完赛，调用方保证不会发生
	}
	stack := g.Board.Spaces[src]
	group := append([]Color(nil), stack[idx:]...)
	g.Board.Spaces[src] = stack[:idx]

	evs := []Event{}
	dest := src + steps

	// 越过终点
	if dest > TrackLen {
		g.Board.Finish = append(g.Board.Finish, group...)
		evs = append(evs, ev(EvMove, moveDesc(c, src, dest, group), moveData(c, src, dest, group)))
		return evs
	}

	// 查板块
	if tile, has := g.Tiles[dest]; has {
		g.Players[tile.Owner].Coins++
		if tile.Kind == Oasis {
			final := dest + 1
			if final > TrackLen {
				g.Board.Finish = append(g.Board.Finish, group...)
			} else {
				g.Board.Spaces[final] = append(g.Board.Spaces[final], group...)
			}
			evs = append(evs, ev(EvMove, moveDesc(c, src, final, group), moveData(c, src, final, group)))
			evs = append(evs, tileEvent(tile, dest))
			return evs
		}
		// 减速：退一格，放底部
		final := dest - 1
		if final < 1 {
			final = 1
		}
		g.Board.Spaces[final] = append(append([]Color(nil), group...), g.Board.Spaces[final]...)
		evs = append(evs, ev(EvMove, moveDesc(c, src, final, group), moveData(c, src, final, group)))
		evs = append(evs, tileEvent(tile, dest))
		return evs
	}

	// 无板块
	g.Board.Spaces[dest] = append(g.Board.Spaces[dest], group...)
	evs = append(evs, ev(EvMove, moveDesc(c, src, dest, group), moveData(c, src, dest, group)))
	return evs
}

func tileEvent(t Tile, space int) Event {
	return ev(EvTile,
		"触发"+TileKindName[t.Kind]+"板块（位于第"+itoa(space)+"格），板块主玩家"+itoa(t.Owner+1)+"获 1 币",
		map[string]any{"位置": space, "类型": TileKindName[t.Kind], "板块主": t.Owner})
}

func moveDesc(c Color, from, to int, group []Color) string {
	s := ColorName[c] + "骆驼从第" + itoa(from) + "格前进到第"
	if to > TrackLen {
		s = ColorName[c] + "骆驼从第" + itoa(from) + "格冲过终点"
	} else {
		s += itoa(to) + "格"
	}
	if len(group) > 1 {
		s += "（携带 " + itoa(len(group)-1) + " 只）"
	}
	return s
}

func moveData(c Color, from, to int, group []Color) map[string]any {
	names := make([]string, len(group))
	for i, g := range group {
		names[i] = ColorName[g]
	}
	return map[string]any{"颜色": ColorName[c], "从": from, "到": to, "携带": names}
}
```

- [ ] **Step 4: 写整数转字符串辅助 `internal/game/util.go`**

```go
package game

import "strconv"

func itoa(n int) string { return strconv.Itoa(n) }
```

- [ ] **Step 5: 运行测试确认通过**

Run: `go test ./internal/game/ -run TestMove -v`
Expected: PASS（全部移动用例）。

- [ ] **Step 6: 提交**

```bash
git add internal/game/move.go internal/game/util.go internal/game/move_test.go
git commit -m "feat(game): 骆驼整叠移动与板块加速/减速效果"
```

---

### Task 5: 板块放置合法性

**Files:**
- Create: `internal/game/tile.go`
- Test: `internal/game/tile_test.go`

**Interfaces:**
- Consumes: `GameState`, `Tile`, `TileKind`, `TrackLen`
- Produces:
  - `func (g *GameState) placeTile(player, space int, kind TileKind) ([]Event, error)`

放置规则：
- 阶段必须为 PhasePlaying。
- `space` ∈ [2, TrackLen]（不可放第 1 格）。
- 该格不能有骆驼。
- 该格及相邻格（±1）不能已有板块。
- 每名玩家每腿最多放一块（若已放，先移除旧块再放——简化为：本腿已放则报错）。

- [ ] **Step 1: 写测试 `tile_test.go`**

```go
package game

import "testing"

func TestPlaceTileOK(t *testing.T) {
	g := NewGame([]string{"甲"})
	g.Phase = PhasePlaying
	evs, err := g.placeTile(0, 5, Oasis)
	if err != nil {
		t.Fatalf("应放置成功，得到 err=%v", err)
	}
	if tile, ok := g.Tiles[5]; !ok || tile.Owner != 0 || tile.Kind != Oasis {
		t.Fatalf("第5格应有玩家0的加速板块")
	}
	if len(evs) != 1 || evs[0].Type != EvPlaceTile {
		t.Fatalf("应产出一条放置板块事件")
	}
}

func TestPlaceTileRejections(t *testing.T) {
	base := func() *GameState { g := NewGame([]string{"甲"}); g.Phase = PhasePlaying; return g }

	if _, err := base().placeTile(0, 1, Oasis); err == nil {
		t.Fatal("第1格应拒绝")
	}
	g := base()
	g.Board.Spaces[5] = []Color{Red}
	if _, err := g.placeTile(0, 5, Oasis); err == nil {
		t.Fatal("有骆驼的格应拒绝")
	}
	g = base()
	g.Tiles[5] = Tile{Owner: 0, Kind: Mirage}
	if _, err := g.placeTile(0, 6, Oasis); err == nil {
		t.Fatal("相邻已有板块应拒绝")
	}
	g = base()
	g.placeTile(0, 5, Oasis)
	if _, err := g.placeTile(0, 9, Mirage); err == nil {
		t.Fatal("本腿重复放置应拒绝")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/game/ -run TestPlaceTile -v`
Expected: FAIL（`placeTile` 未定义）。

- [ ] **Step 3: 实现 `tile.go`**

```go
package game

import "errors"

func (g *GameState) placeTile(player, space int, kind TileKind) ([]Event, error) {
	if g.Phase != PhasePlaying {
		return nil, errors.New("对局未在进行中")
	}
	if space < 2 || space > TrackLen {
		return nil, errors.New("板块只能放在第 2 至 16 格")
	}
	if len(g.Board.Spaces[space]) > 0 {
		return nil, errors.New("该格已有骆驼，不能放板块")
	}
	for _, s := range []int{space - 1, space, space + 1} {
		if _, ok := g.Tiles[s]; ok {
			return nil, errors.New("该格或相邻格已有板块")
		}
	}
	for _, t := range g.Tiles {
		if t.Owner == player {
			return nil, errors.New("本腿你已放置过板块")
		}
	}
	g.Tiles[space] = Tile{Owner: player, Kind: kind}
	desc := "玩家" + itoa(player+1) + "在第" + itoa(space) + "格放置" + TileKindName[kind] + "板块"
	return []Event{ev(EvPlaceTile, desc, map[string]any{"玩家": player, "位置": space, "类型": TileKindName[kind]})}, nil
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/game/ -run TestPlaceTile -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/game/tile.go internal/game/tile_test.go
git commit -m "feat(game): 板块放置合法性校验"
```

---

### Task 6: 腿部下注与结腿结算

**Files:**
- Create: `internal/game/leg.go`
- Test: `internal/game/leg_test.go`

**Interfaces:**
- Consumes: `GameState`, `Color`, `LegBetTicket`, `Board.Ranking`, `Pyramid`, `Tile`
- Produces:
  - `func (g *GameState) takeLegBet(player int, c Color) ([]Event, error)` —— 取该色顶部下注牌进手；无牌报错
  - `func (g *GameState) scoreLeg() []Event` —— 结算所有玩家腿部下注（第1名=面值，第2名=+1，其他=-1），清空玩家腿部牌、重置 LegBets、重填金字塔、回收板块、Leg++

- [ ] **Step 1: 写测试 `leg_test.go`**

```go
package game

import "testing"

func TestTakeLegBet(t *testing.T) {
	g := NewGame([]string{"甲"})
	g.Phase = PhasePlaying
	_, err := g.takeLegBet(0, Red)
	if err != nil {
		t.Fatalf("应成功取牌，err=%v", err)
	}
	if len(g.Players[0].LegTickets) != 1 || g.Players[0].LegTickets[0].Value != 5 {
		t.Fatal("应取到红色面值5的牌")
	}
	if len(g.LegBets[Red]) != 3 {
		t.Fatalf("红色应剩3张，得到 %d", len(g.LegBets[Red]))
	}
	// 取空
	g.LegBets[Green] = nil
	if _, err := g.takeLegBet(0, Green); err == nil {
		t.Fatal("无牌应报错")
	}
}

func TestScoreLeg(t *testing.T) {
	g := NewGame([]string{"甲", "乙"})
	g.Phase = PhasePlaying
	// 名次：红第1、黄第2、绿其他
	g.Board.Spaces[10] = []Color{Red}
	g.Board.Spaces[8] = []Color{Yellow}
	g.Board.Spaces[6] = []Color{Green}
	// 甲押红(面值5)，乙押黄(+1)与绿(-1)
	g.Players[0].LegTickets = []LegBetTicket{{Red, 5}}
	g.Players[1].LegTickets = []LegBetTicket{{Yellow, 3}, {Green, 2}}

	g.scoreLeg()

	if g.Players[0].Coins != 5 {
		t.Fatalf("甲应得5，得到 %d", g.Players[0].Coins)
	}
	if g.Players[1].Coins != 0 { // +1 -1 = 0
		t.Fatalf("乙应为0，得到 %d", g.Players[1].Coins)
	}
	if len(g.Players[0].LegTickets) != 0 {
		t.Fatal("结腿后应清空腿部牌")
	}
	if len(g.LegBets[Red]) != 4 || len(g.Pyramid.Remaining) != 5 {
		t.Fatal("结腿后应重置下注牌与金字塔")
	}
	if g.Leg != 1 {
		t.Fatalf("腿计数应+1，得到 %d", g.Leg)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/game/ -run "TestTakeLegBet|TestScoreLeg" -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 实现 `leg.go`**

```go
package game

import "errors"

func (g *GameState) takeLegBet(player int, c Color) ([]Event, error) {
	if g.Phase != PhasePlaying {
		return nil, errors.New("对局未在进行中")
	}
	tickets := g.LegBets[c]
	if len(tickets) == 0 {
		return nil, errors.New("该颜色腿部下注牌已被取完")
	}
	top := tickets[0]
	g.LegBets[c] = tickets[1:]
	g.Players[player].LegTickets = append(g.Players[player].LegTickets, top)
	desc := "玩家" + itoa(player+1) + "押注" + ColorName[c] + "骆驼本腿领先（面值" + itoa(top.Value) + "）"
	return []Event{ev(EvLegBet, desc, map[string]any{"玩家": player, "颜色": ColorName[c], "面值": top.Value})}, nil
}

// scoreLeg 结算本腿并重置腿级状态。
func (g *GameState) scoreLeg() []Event {
	rank := g.Board.Ranking()
	var first, second Color
	if len(rank) > 0 {
		first = rank[0]
	}
	if len(rank) > 1 {
		second = rank[1]
	}
	evs := []Event{ev(EvLegEnd, "第"+itoa(g.Leg+1)+"腿结束，结算腿部下注", nil)}
	for i, p := range g.Players {
		if len(p.LegTickets) == 0 {
			continue
		}
		before := p.Coins
		for _, t := range p.LegTickets {
			switch t.Color {
			case first:
				p.Coins += t.Value
			case second:
				p.Coins++
			default:
				p.Coins--
			}
		}
		p.LegTickets = nil
		evs = append(evs, ev(EvPayout,
			"玩家"+itoa(i+1)+"腿部结算："+itoa(before)+" → "+itoa(p.Coins)+" 币",
			map[string]any{"玩家": i, "结算前": before, "结算后": p.Coins}))
	}
	// 重置腿级状态
	g.LegBets = newLegBets()
	g.Pyramid.Refill()
	g.Tiles = map[int]Tile{}
	g.Leg++
	return evs
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/game/ -run "TestTakeLegBet|TestScoreLeg" -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/game/leg.go internal/game/leg_test.go
git commit -m "feat(game): 腿部下注与结腿结算"
```

---

### Task 7: 整局下注与赛程结束结算

**Files:**
- Create: `internal/game/overall.go`
- Test: `internal/game/overall_test.go`

**Interfaces:**
- Consumes: `GameState`, `OverallBet`, `Color`, `Board.Ranking`, `Board.Finish`
- Produces:
  - `func (g *GameState) placeOverallBet(player int, c Color, winner bool) ([]Event, error)` —— winner=true 押冠军堆，false 押垫底堆；对应颜色牌用过即不可再押（同堆）
  - `func (g *GameState) raceFinished() bool` —— Finish 非空即完赛
  - `func (g *GameState) scoreRace() []Event` —— 按押注顺序结算冠军/垫底堆并宣布胜者
  - `var overallPayout = []int{8, 5, 3, 2}`；`func payoutAt(rank int) int`

- [ ] **Step 1: 写测试 `overall_test.go`**

```go
package game

import "testing"

func TestPayoutAt(t *testing.T) {
	cases := map[int]int{0: 8, 1: 5, 2: 3, 3: 2, 4: 1, 9: 1}
	for rank, want := range cases {
		if got := payoutAt(rank); got != want {
			t.Fatalf("payoutAt(%d)=%d，期望 %d", rank, got, want)
		}
	}
}

func TestPlaceOverallBet(t *testing.T) {
	g := NewGame([]string{"甲"})
	g.Phase = PhasePlaying
	if _, err := g.placeOverallBet(0, Red, true); err != nil {
		t.Fatalf("应成功，err=%v", err)
	}
	if len(g.WinnerStack) != 1 || g.WinnerStack[0].Color != Red {
		t.Fatal("冠军堆应含红")
	}
	if g.Players[0].WinnerCards[Red] {
		t.Fatal("红冠军牌应已用掉")
	}
	if _, err := g.placeOverallBet(0, Red, true); err == nil {
		t.Fatal("同色冠军牌重复应报错")
	}
	// 垫底牌仍可用
	if _, err := g.placeOverallBet(0, Red, false); err != nil {
		t.Fatalf("红垫底牌应仍可用，err=%v", err)
	}
}

func TestScoreRace(t *testing.T) {
	g := NewGame([]string{"甲", "乙"})
	g.Phase = PhasePlaying
	// 终局名次：红第1 ... 紫最后
	g.Board.Finish = []Color{Red}          // 红完赛=第1
	g.Board.Spaces[2] = []Color{Purple}    // 紫最后
	g.Board.Spaces[5] = []Color{Yellow, Green, Blue}
	// 甲押红冠军(正确,rank0=8)、押黄冠军(错=-1)
	g.WinnerStack = []OverallBet{{0, Red}, {0, Yellow}}
	// 乙押紫垫底(正确,rank0=8)
	g.LoserStack = []OverallBet{{1, Purple}}

	g.scoreRace()

	if g.Players[0].Coins != 7 { // +8 -1
		t.Fatalf("甲应为7，得到 %d", g.Players[0].Coins)
	}
	if g.Players[1].Coins != 8 {
		t.Fatalf("乙应为8，得到 %d", g.Players[1].Coins)
	}
	if g.Phase != PhaseFinished {
		t.Fatal("结算后应进入 PhaseFinished")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/game/ -run "TestPayoutAt|TestPlaceOverallBet|TestScoreRace" -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 实现 `overall.go`**

```go
package game

import "errors"

var overallPayout = []int{8, 5, 3, 2}

func payoutAt(rank int) int {
	if rank < len(overallPayout) {
		return overallPayout[rank]
	}
	return 1
}

func (g *GameState) placeOverallBet(player int, c Color, winner bool) ([]Event, error) {
	if g.Phase != PhasePlaying {
		return nil, errors.New("对局未在进行中")
	}
	p := g.Players[player]
	set := p.WinnerCards
	kind := "冠军"
	if !winner {
		set = p.LoserCards
		kind = "垫底"
	}
	if !set[c] {
		return nil, errors.New("你已用过该颜色的" + kind + "下注牌")
	}
	set[c] = false
	bet := OverallBet{Player: player, Color: c}
	if winner {
		g.WinnerStack = append(g.WinnerStack, bet)
	} else {
		g.LoserStack = append(g.LoserStack, bet)
	}
	desc := "玩家" + itoa(player+1) + "押注" + ColorName[c] + "骆驼为整局" + kind
	return []Event{ev(EvOverall, desc, map[string]any{"玩家": player, "颜色": ColorName[c], "冠军": winner})}, nil
}

func (g *GameState) raceFinished() bool { return len(g.Board.Finish) > 0 }

// scoreRace 结算整局冠军/垫底堆，宣布胜者，进入结束阶段。
func (g *GameState) scoreRace() []Event {
	rank := g.Board.Ranking()
	var champion, last Color
	if len(rank) > 0 {
		champion = rank[0]
		last = rank[len(rank)-1]
	}
	evs := []Event{ev(EvRaceEnd, "赛程结束！"+ColorName[champion]+"骆驼夺冠，"+ColorName[last]+"骆驼垫底", map[string]any{"冠军": ColorName[champion], "垫底": ColorName[last]})}

	score := func(stack []OverallBet, target Color, label string) {
		correct := 0
		for _, b := range stack {
			delta := -1
			if b.Color == target {
				delta = payoutAt(correct)
				correct++
			}
			g.Players[b.Player].Coins += delta
			evs = append(evs, ev(EvPayout,
				"玩家"+itoa(b.Player+1)+"的"+label+"押注（"+ColorName[b.Color]+"）结算 "+itoa(delta)+" 币",
				map[string]any{"玩家": b.Player, "颜色": ColorName[b.Color], "增减": delta}))
		}
	}
	score(g.WinnerStack, champion, "冠军")
	score(g.LoserStack, last, "垫底")

	g.Phase = PhaseFinished
	return evs
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/game/ -run "TestPayoutAt|TestPlaceOverallBet|TestScoreRace" -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/game/overall.go internal/game/overall_test.go
git commit -m "feat(game): 整局冠军/垫底下注与赛程结算"
```

---

### Task 8: 回合动作分发与状态机

**Files:**
- Create: `internal/game/action.go`
- Create: `internal/game/apply.go`
- Test: `internal/game/apply_test.go`

**Interfaces:**
- Consumes: 前述全部
- Produces:
  - `type ActionType string`；常量 `ActRoll, ActLegBet, ActPlaceTile, ActWinnerBet, ActLoserBet ActionType`
  - `type Action struct { Type ActionType; Player int; Color Color; Space int; TileKind TileKind }`
  - `func (g *GameState) Start(rng RNG) ([]Event, error)` —— 从 PhaseLobby 起局：布置起跑（每色掷 1-3 定初始格，同格可叠），设 PhasePlaying、Current=0、Leg=0，重填金字塔
  - `func (g *GameState) Apply(a Action, rng RNG) ([]Event, error)` —— 校验阶段/回合归属/合法性 → 执行 → 若掷骰致金字塔空则 `scoreLeg` → 若完赛则 `scoreRace`（否则推进 Current 到下一位）→ 追加 `EvTurn`

赛程结束时不再推进回合。掷骰动作：调用 `pyramid.Roll` → `moveCamel` → 玩家 +1 币。

- [ ] **Step 1: 写测试 `apply_test.go`**

```go
package game

import "testing"

func TestStartPlacesCamels(t *testing.T) {
	g := NewGame([]string{"甲", "乙"})
	// 5 色各掷一次：值都取 Intn(3)=0 → 1 格；颜色顺序 Intn 依次取 0
	rng := &fakeRNG{vals: make([]int, 20)} // 全 0
	if _, err := g.Start(rng); err != nil {
		t.Fatalf("起局应成功，err=%v", err)
	}
	if g.Phase != PhasePlaying {
		t.Fatal("起局后应 PhasePlaying")
	}
	total := 0
	for s := 1; s <= TrackLen; s++ {
		total += len(g.Board.Spaces[s])
	}
	if total != 5 {
		t.Fatalf("应有5只骆驼在赛道，得到 %d", total)
	}
}

func TestApplyRollAdvancesTurn(t *testing.T) {
	g := NewGame([]string{"甲", "乙"})
	rng := &fakeRNG{vals: make([]int, 40)}
	g.Start(rng)
	before := g.Current
	evs, err := g.Apply(Action{Type: ActRoll, Player: before}, rng)
	if err != nil {
		t.Fatalf("掷骰应成功，err=%v", err)
	}
	if g.Players[before].Coins != 1 {
		t.Fatalf("掷骰玩家应+1币，得到 %d", g.Players[before].Coins)
	}
	if g.Current == before {
		t.Fatal("回合应推进到下一玩家")
	}
	// 事件里应含掷骰与回合提示
	types := map[EventType]bool{}
	for _, e := range evs {
		types[e.Type] = true
	}
	if !types[EvRoll] || !types[EvTurn] {
		t.Fatalf("应含掷骰与回合事件，得到 %v", types)
	}
}

func TestApplyWrongTurnRejected(t *testing.T) {
	g := NewGame([]string{"甲", "乙"})
	rng := &fakeRNG{vals: make([]int, 40)}
	g.Start(rng)
	notCurrent := (g.Current + 1) % 2
	if _, err := g.Apply(Action{Type: ActRoll, Player: notCurrent}, rng); err == nil {
		t.Fatal("非当前玩家操作应报错")
	}
}

func TestApplyLegEndOnPyramidEmpty(t *testing.T) {
	g := NewGame([]string{"甲"})
	rng := &fakeRNG{vals: make([]int, 40)}
	g.Start(rng)
	g.Pyramid = Pyramid{Remaining: []Color{Red}} // 只剩一色，掷完即结腿
	legBefore := g.Leg
	g.Apply(Action{Type: ActRoll, Player: g.Current}, rng)
	if g.Leg != legBefore+1 {
		t.Fatalf("金字塔掷空应结腿，Leg 应+1，得到 %d", g.Leg)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/game/ -run TestApply -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 实现 `action.go`**

```go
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
```

- [ ] **Step 4: 实现 `apply.go`**

```go
package game

import "errors"

// Start 起局：布置起跑并进入进行中。
func (g *GameState) Start(rng RNG) ([]Event, error) {
	if g.Phase != PhaseLobby {
		return nil, errors.New("对局已开始")
	}
	if len(g.Players) < 2 {
		return nil, errors.New("至少需要 2 名玩家")
	}
	evs := []Event{}
	for _, c := range RacingColors {
		start := rng.Intn(3) + 1 // 1..3
		g.Board.Spaces[start] = append(g.Board.Spaces[start], c)
		evs = append(evs, ev(EvMove, ColorName[c]+"骆驼起跑于第"+itoa(start)+"格",
			map[string]any{"颜色": ColorName[c], "到": start}))
	}
	g.Pyramid.Refill()
	g.Phase = PhasePlaying
	g.Current = 0
	g.Leg = 0
	evs = append(evs, turnEvent(g))
	return evs, nil
}

// Apply 处理一次动作。
func (g *GameState) Apply(a Action, rng RNG) ([]Event, error) {
	if g.Phase != PhasePlaying {
		return nil, errors.New("对局未在进行中")
	}
	if a.Player != g.Current {
		return nil, errors.New("现在不是你的回合")
	}

	var evs []Event
	switch a.Type {
	case ActRoll:
		color, value, ok := g.Pyramid.Roll(rng)
		if !ok {
			return nil, errors.New("金字塔已空")
		}
		g.Players[a.Player].Coins++
		evs = append(evs, ev(EvRoll,
			"玩家"+itoa(a.Player+1)+"掷出"+ColorName[color]+"骰子 "+itoa(value)+" 点，获 1 币",
			map[string]any{"玩家": a.Player, "颜色": ColorName[color], "点数": value}))
		evs = append(evs, g.moveCamel(color, value)...)
	case ActLegBet:
		sub, err := g.takeLegBet(a.Player, a.Color)
		if err != nil {
			return nil, err
		}
		evs = append(evs, sub...)
	case ActPlaceTile:
		sub, err := g.placeTile(a.Player, a.Space, a.TileKind)
		if err != nil {
			return nil, err
		}
		evs = append(evs, sub...)
	case ActWinnerBet:
		sub, err := g.placeOverallBet(a.Player, a.Color, true)
		if err != nil {
			return nil, err
		}
		evs = append(evs, sub...)
	case ActLoserBet:
		sub, err := g.placeOverallBet(a.Player, a.Color, false)
		if err != nil {
			return nil, err
		}
		evs = append(evs, sub...)
	default:
		return nil, errors.New("未知动作类型")
	}

	// 完赛优先于结腿判定
	if g.raceFinished() {
		evs = append(evs, g.scoreLeg()...)
		evs = append(evs, g.scoreRace()...)
		return evs, nil
	}
	// 金字塔掷空则结腿
	if g.Pyramid.Empty() {
		evs = append(evs, g.scoreLeg()...)
	}
	// 推进回合
	g.Current = (g.Current + 1) % len(g.Players)
	evs = append(evs, turnEvent(g))
	return evs, nil
}

func turnEvent(g *GameState) Event {
	return ev(EvTurn, "轮到玩家"+itoa(g.Current+1)+"（"+g.Players[g.Current].Name+"）行动",
		map[string]any{"当前玩家": g.Current, "腿": g.Leg})
}
```

- [ ] **Step 5: 运行完整引擎测试**

Run: `go test ./internal/game/ -v`
Expected: 全部 PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/game/action.go internal/game/apply.go internal/game/apply_test.go
git commit -m "feat(game): 回合动作分发、起局与结腿/完赛状态机"
```

---

## Self-Review

**Spec coverage（对照 spec 第 5 节规则）:**
- 赛道 16 格 / 骆驼叠序 → Task 1 `Board`、Task 2 排名、Task 4 移动 ✅
- 金字塔骰子与计数 → Task 3、结腿重填 Task 6 ✅
- 回合五选一动作 → Task 8 `Apply` ✅
- 移动整叠 + 板块 +1/-1 + 板块主得币 → Task 4 ✅
- 腿结束结算 → Task 6 ✅
- 冠军/垫底下注 + 赛程结算 → Task 7 ✅
- 中文事件描述（日志/动画共用源）→ 各任务 `ev(...)` Desc 均中文 ✅
- 随机可测 → Task 3 `RNG` 注入 ✅
- 说明：整局下注采用「每色冠军牌与垫底牌各一张」的清晰数字化简化（spec 第 9 节允许后续调整），已在 Global Constraints 记录。

**Placeholder scan:** 无占位符、无 TODO/TBD，每个代码步骤均为可直接落地的完整代码。

**Type consistency:** `Apply`/`Start` 签名 `(rng RNG)` 与 Task 3 一致；`moveCamel/scoreLeg/scoreRace/placeTile/takeLegBet/placeOverallBet` 均返回 `[]Event`（`moveCamel` 无 error，其余含 error），调用处已匹配。`Event.Data` 为 `map[string]any`，全程一致。

**未覆盖但属后续计划：** 网络/协议/房间/日志封装/入口在计划 B；此处 `internal/game` 不含网络依赖，符合 Global Constraints。
