package game

// Locate 返回骆驼所在位置。space==0 表示在 Finish 区，index 为其在 Finish 中的下标；
// ok==false 表示尚未上场。
func (b *Board) Locate(c Color) (space, index int, ok bool) {
	for i, cc := range b.Finish {
		if cc == c {
			return 0, i, true
		}
	}
	for s := 1; s <= TrackLen; s++ {
		for i, cc := range b.Spaces[s] {
			if cc == c {
				return s, i, true
			}
		}
	}
	return 0, 0, false
}

// Ranking 返回当前名次，领先者在前。
func (b *Board) Ranking() []Color {
	out := make([]Color, 0, len(RacingColors))
	// Finish：顶→底最领先
	for i := len(b.Finish) - 1; i >= 0; i-- {
		out = append(out, b.Finish[i])
	}
	// 赛道：空间号大者领先，同格顶→底
	for s := TrackLen; s >= 1; s-- {
		stack := b.Spaces[s]
		for i := len(stack) - 1; i >= 0; i-- {
			out = append(out, stack[i])
		}
	}
	return out
}
