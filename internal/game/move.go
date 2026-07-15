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
		carried := ""
		for i := 1; i < len(group); i++ {
			if i > 1 {
				carried += "/"
			}
			carried += ColorName[group[i]]
		}
		s += "（携带" + carried + "）"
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
