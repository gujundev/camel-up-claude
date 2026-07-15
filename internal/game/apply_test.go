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
	// 注：Start 要求至少 2 名玩家，故此处用两人局；测试焦点是金字塔掷空触发结腿，
	// 与玩家人数无关。
	g := NewGame([]string{"甲", "乙"})
	rng := &fakeRNG{vals: make([]int, 40)}
	g.Start(rng)
	g.Pyramid = Pyramid{Remaining: []Color{Red}} // 只剩一色，掷完即结腿
	legBefore := g.Leg
	g.Apply(Action{Type: ActRoll, Player: g.Current}, rng)
	if g.Leg != legBefore+1 {
		t.Fatalf("金字塔掷空应结腿，Leg 应+1，得到 %d", g.Leg)
	}
}
