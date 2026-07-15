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
