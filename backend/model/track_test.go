package model

import (
	"encoding/json"
	"testing"
)

// TestTrackDetailJSONKeepsTrackNested 锁住前后端共用的 JSON 形状。
//
// 曾经把 Track 写成匿名嵌入：Go 侧一切正常，但序列化后 id/fileName
// 被平铺到顶层，而前端按 detail.track 读取，结果编辑面板永远空白。
// 这个断言让"改回匿名嵌入"在测试阶段就失败，而不是等到界面上才暴露。
func TestTrackDetailJSONKeepsTrackNested(t *testing.T) {
	detail := TrackDetail{
		Track: Track{
			ID:       "t-1",
			Path:     "D:/music/a.mp3",
			FileName: "a.mp3",
			Dirty:    true,
		},
		Tags: TagFields{Title: "夜曲", Artist: "周杰伦"},
	}

	data, err := json.Marshal(detail)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}

	if _, ok := raw["track"]; !ok {
		t.Fatalf("TrackDetail 缺少 track 字段，实际 JSON: %s", data)
	}
	if _, ok := raw["id"]; ok {
		t.Fatalf("Track 字段被平铺到顶层，前端将读不到 detail.track: %s", data)
	}
	if _, ok := raw["tags"]; !ok {
		t.Fatalf("TrackDetail 缺少 tags 字段: %s", data)
	}

	var track Track
	if err := json.Unmarshal(raw["track"], &track); err != nil {
		t.Fatalf("解析 track 失败: %v", err)
	}
	if track.ID != "t-1" || track.FileName != "a.mp3" || !track.Dirty {
		t.Fatalf("track 内容不正确: %+v", track)
	}
}
