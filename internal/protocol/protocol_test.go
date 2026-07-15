package protocol

import (
	"encoding/json"
	"testing"

	"camelup/internal/game"
)

func TestParseC2S(t *testing.T) {
	raw := `{"type":"加入房间","昵称":"甲"}`
	msg, err := ParseC2S([]byte(raw))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if msg.Type != "加入房间" || msg.昵称 != "甲" {
		t.Fatalf("解析结果不对: %+v", msg)
	}
}

func TestParseC2SBadJSON(t *testing.T) {
	_, err := ParseC2S([]byte(`not json`))
	if err == nil {
		t.Fatal("应报错")
	}
}

func TestS2CMarshal(t *testing.T) {
	msg := S2CMsg{Type: "错误", 错误: "非法操作"}
	data, err := msg.Marshal()
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var m map[string]any
	json.Unmarshal(data, &m)
	if m["type"] != "错误" || m["错误"] != "非法操作" {
		t.Fatalf("序列化结果不对: %s", data)
	}
}

func TestBuildSnapshot(t *testing.T) {
	g := game.NewGame([]string{"甲", "乙"})
	g.Phase = game.PhasePlaying
	g.Board.Spaces[3] = []game.Color{game.Red, game.Yellow}
	g.Board.Spaces[5] = []game.Color{game.Green}
	snap := BuildSnapshot(g)
	if snap.阶段 != "进行中" {
		t.Fatalf("阶段应为进行中，得到 %s", snap.阶段)
	}
	if len(snap.玩家) != 2 {
		t.Fatalf("应有2名玩家")
	}
	if snap.金字塔剩余 != 5 {
		t.Fatalf("金字塔应剩5，得到 %d", snap.金字塔剩余)
	}
	if len(snap.排名) == 0 {
		t.Fatal("排名不应为空")
	}
}

// TestSnapshotMarshalDeep 验证快照及嵌套结构（玩家/赛道等）能被正确
// JSON 序列化——中文字段名在 Go 中不属于导出标识符，若快照类型未妥善
// 处理会导致这些字段在 json.Marshal 时被静默丢弃。
func TestSnapshotMarshalDeep(t *testing.T) {
	g := game.NewGame([]string{"甲", "乙"})
	g.Phase = game.PhasePlaying
	g.Board.Spaces[3] = []game.Color{game.Red, game.Yellow}
	snap := BuildSnapshot(g)

	msg := S2CMsg{Type: "快照", 快照: snap}
	data, err := msg.Marshal()
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	snapMap, ok := m["快照"].(map[string]any)
	if !ok {
		t.Fatalf("快照字段丢失或类型不对: %s", data)
	}
	if snapMap["阶段"] != "进行中" {
		t.Fatalf("阶段字段丢失: %s", data)
	}
	players, ok := snapMap["玩家"].([]any)
	if !ok || len(players) != 2 {
		t.Fatalf("玩家字段丢失或数量不对: %s", data)
	}
	firstPlayer, ok := players[0].(map[string]any)
	if !ok || firstPlayer["名字"] != "甲" {
		t.Fatalf("玩家嵌套字段丢失: %s", data)
	}
	track, ok := snapMap["赛道"].([]any)
	if !ok || len(track) != 1 {
		t.Fatalf("赛道字段丢失或数量不对: %s", data)
	}
	space, ok := track[0].(map[string]any)
	if !ok || space["格号"] != float64(3) {
		t.Fatalf("赛道嵌套字段丢失: %s", data)
	}
	camels, ok := space["骆驼"].([]any)
	if !ok || len(camels) != 2 || camels[0] != "红" {
		t.Fatalf("骆驼嵌套字段丢失: %s", data)
	}
}
