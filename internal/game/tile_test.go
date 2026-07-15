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
