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
