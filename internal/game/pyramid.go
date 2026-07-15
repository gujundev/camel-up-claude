package game

import "math/rand"

// RNG 随机源接口，便于注入确定性实现做测试。
type RNG interface {
	Intn(n int) int
}

type mathRNG struct{ r *rand.Rand }

func (m *mathRNG) Intn(n int) int { return m.r.Intn(n) }

// NewRNG 生产用随机源。
func NewRNG(seed int64) RNG { return &mathRNG{r: rand.New(rand.NewSource(seed))} }

// Empty 金字塔是否已掷空。
func (p *Pyramid) Empty() bool { return len(p.Remaining) == 0 }

// Roll 随机取一色骰子并移除，value ∈ [1,3]。空时 ok=false。
func (p *Pyramid) Roll(rng RNG) (color Color, value int, ok bool) {
	if len(p.Remaining) == 0 {
		return 0, 0, false
	}
	idx := rng.Intn(len(p.Remaining))
	color = p.Remaining[idx]
	p.Remaining = append(p.Remaining[:idx], p.Remaining[idx+1:]...)
	value = rng.Intn(3) + 1
	return color, value, true
}

// Refill 重填为全部 5 色。
func (p *Pyramid) Refill() {
	r := make([]Color, len(RacingColors))
	copy(r, RacingColors)
	p.Remaining = r
}
