package game

import "testing"

func TestLocateAndRanking(t *testing.T) {
	var b Board
	// 第 3 格自底向上：红、黄；第 5 格：绿
	b.Spaces[3] = []Color{Red, Yellow}
	b.Spaces[5] = []Color{Green}
	// 蓝已完赛（Finish 顶部最领先）
	b.Finish = []Color{Blue}

	if s, i, ok := b.Locate(Yellow); !ok || s != 3 || i != 1 {
		t.Fatalf("黄应在第3格下标1，得到 s=%d i=%d ok=%v", s, i, ok)
	}
	if s, _, ok := b.Locate(Blue); !ok || s != 0 {
		t.Fatalf("蓝应在 Finish 区(space=0)，得到 s=%d ok=%v", s, ok)
	}
	if _, _, ok := b.Locate(Purple); ok {
		t.Fatal("紫尚未上场，应 ok=false")
	}

	want := []Color{Blue, Green, Yellow, Red} // 完赛蓝 > 5格绿 > 3格(顶黄,底红)
	got := b.Ranking()
	if len(got) != len(want) {
		t.Fatalf("排名长度 %d != %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("排名[%d]=%s，期望 %s", i, ColorName[got[i]], ColorName[want[i]])
		}
	}
}
