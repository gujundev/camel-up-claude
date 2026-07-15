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
