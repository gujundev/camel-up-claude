package game

import "testing"

// fakeRNG 按预设序列返回 Intn 结果，便于确定性测试。
type fakeRNG struct {
	vals []int
	i    int
}

func (f *fakeRNG) Intn(n int) int {
	v := f.vals[f.i] % n
	f.i++
	return v
}

func TestPyramidRoll(t *testing.T) {
	p := freshPyramid()
	// 第一次：选 Remaining 下标 0(红)，值 = 2(=Intn(3) 返回1 → +1)
	rng := &fakeRNG{vals: []int{0, 1}}
	c, v, ok := p.Roll(rng)
	if !ok || c != Red || v != 2 {
		t.Fatalf("期望 红/2/ok，得到 %s/%d/%v", ColorName[c], v, ok)
	}
	if len(p.Remaining) != 4 {
		t.Fatalf("掷后应剩 4 色，得到 %d", len(p.Remaining))
	}
	for _, rc := range p.Remaining {
		if rc == Red {
			t.Fatal("红应已从 Remaining 移除")
		}
	}
}

func TestPyramidEmptyAndRefill(t *testing.T) {
	p := Pyramid{Remaining: []Color{Red}}
	rng := &fakeRNG{vals: []int{0, 0}}
	p.Roll(rng)
	if !p.Empty() {
		t.Fatal("掷完最后一色后应为空")
	}
	if _, _, ok := p.Roll(rng); ok {
		t.Fatal("空金字塔再掷应 ok=false")
	}
	p.Refill()
	if len(p.Remaining) != 5 {
		t.Fatalf("重填后应有 5 色，得到 %d", len(p.Remaining))
	}
}
