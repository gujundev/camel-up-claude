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
