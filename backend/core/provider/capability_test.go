package provider

import (
	"testing"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// 能力开关必须是最终裁决：源勾了但能力关了，也不能参与对应搜索。
func TestCapabilityGate(t *testing.T) {
	r := NewRegistry()
	r.Register(newFake("a", "A", model.CapabilityTags, model.CapabilityCover))
	r.Register(newFake("b", "B", model.CapabilityLyrics))

	r.Configure(model.ProvidersSettings{
		Order:       []string{"a", "b"},
		Enabled:     map[string]bool{"a": true, "b": true},
		SearchLimit: 25,
		Capabilities: map[string]map[string]bool{
			"a": {model.CapabilityTags: false, model.CapabilityCover: true},
		},
	})

	if got := r.EnabledFor(model.CapabilityTags, nil); len(got) != 0 {
		t.Fatalf("关掉标签能力的源仍参与搜索: %v", got)
	}
	if got := r.EnabledFor(model.CapabilityCover, nil); len(got) != 1 || got[0] != "a" {
		t.Fatalf("封面能力过滤异常: %v", got)
	}
	if got := r.EnabledFor(model.CapabilityLyrics, nil); len(got) != 1 || got[0] != "b" {
		t.Fatalf("歌词能力过滤异常: %v", got)
	}
	if r.SearchLimit() != 25 {
		t.Fatalf("搜索上限未生效: %d", r.SearchLimit())
	}

	// 未配置能力的源按全开处理，旧配置升级后不会突然失效。
	r2 := NewRegistry()
	r2.Register(newFake("c", "C", model.CapabilityTags))
	r2.Configure(model.ProvidersSettings{Order: []string{"c"}, Enabled: map[string]bool{"c": true}})
	if got := r2.EnabledFor(model.CapabilityTags, nil); len(got) != 1 {
		t.Fatalf("缺省能力应全开: %v", got)
	}
}

// only 参数与能力开关取交集：单次"只搜这个源"也不能绕过能力开关。
func TestEnabledForIntersectsOnly(t *testing.T) {
	r := NewRegistry()
	r.Register(newFake("a", "A", model.CapabilityTags))
	r.Register(newFake("b", "B", model.CapabilityTags))
	r.Configure(model.ProvidersSettings{
		Order:   []string{"a", "b"},
		Enabled: map[string]bool{"a": true, "b": true},
		Capabilities: map[string]map[string]bool{
			"b": {model.CapabilityTags: false},
		},
	})
	if got := r.EnabledFor(model.CapabilityTags, []string{"b"}); len(got) != 0 {
		t.Fatalf("only 不应绕过能力开关: %v", got)
	}
}
