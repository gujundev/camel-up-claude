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
