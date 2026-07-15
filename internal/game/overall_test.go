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
