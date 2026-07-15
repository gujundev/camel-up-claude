package game

import "errors"

func (g *GameState) takeLegBet(player int, c Color) ([]Event, error) {
	if g.Phase != PhasePlaying {
		return nil, errors.New("对局未在进行中")
	}
	tickets := g.LegBets[c]
	if len(tickets) == 0 {
		return nil, errors.New("该颜色腿部下注牌已被取完")
	}
	top := tickets[0]
	g.LegBets[c] = tickets[1:]
	g.Players[player].LegTickets = append(g.Players[player].LegTickets, top)
	desc := "玩家" + itoa(player+1) + "押注" + ColorName[c] + "骆驼本腿领先（面值" + itoa(top.Value) + "）"
	return []Event{ev(EvLegBet, desc, map[string]any{"玩家": player, "颜色": ColorName[c], "面值": top.Value})}, nil
}

// scoreLeg 结算本腿并重置腿级状态。
func (g *GameState) scoreLeg() []Event {
	rank := g.Board.Ranking()
	var first, second Color
	if len(rank) > 0 {
		first = rank[0]
	}
	if len(rank) > 1 {
		second = rank[1]
	}
	evs := []Event{ev(EvLegEnd, "第"+itoa(g.Leg+1)+"腿结束，结算腿部下注", nil)}
	for i, p := range g.Players {
		if len(p.LegTickets) == 0 {
			continue
		}
		before := p.Coins
		for _, t := range p.LegTickets {
			switch t.Color {
			case first:
				p.Coins += t.Value
			case second:
				p.Coins++
			default:
				p.Coins--
			}
		}
		p.LegTickets = nil
		evs = append(evs, ev(EvPayout,
			"玩家"+itoa(i+1)+"腿部结算："+itoa(before)+" → "+itoa(p.Coins)+" 币",
			map[string]any{"玩家": i, "结算前": before, "结算后": p.Coins}))
	}
	// 重置腿级状态
	g.LegBets = newLegBets()
	g.Pyramid.Refill()
	g.Tiles = map[int]Tile{}
	g.Leg++
	return evs
}
