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
