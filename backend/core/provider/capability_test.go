package provider

import (
	"context"
	"testing"
	"time"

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

// 源勾选、能力激活、Key 填好三者缺一不可。
func TestKeyConfigIsPartOfCapabilityGate(t *testing.T) {
	r := NewRegistry()
	p := newFake("keyed", "需要 Key", model.CapabilityTags)
	p.info.NeedsKey = true
	r.Register(p)
	r.Configure(model.ProvidersSettings{
		Order:          []string{"keyed"},
		Enabled:        map[string]bool{"keyed": true},
		AllowNetwork:   true,
		SearchLimit:    10,
		TimeoutSeconds: 5,
		Concurrency:    1,
	})

	if got := r.EnabledFor(model.CapabilityTags, nil); len(got) != 0 {
		t.Fatalf("没填 Key 的源不应参与搜索: %v", got)
	}
	if r.List()[0].Configured || r.List()[0].Ready {
		t.Fatal("没填 Key 的源不应显示为已配置或就绪")
	}
	cand := model.MatchCandidate{ID: "keyed:1", ProviderID: "keyed"}
	if _, err := r.Detail(context.Background(), cand); err == nil {
		t.Fatal("没填 Key 时不应发起详情请求")
	}

	r.Configure(model.ProvidersSettings{
		Order:          []string{"keyed"},
		Enabled:        map[string]bool{"keyed": true},
		AllowNetwork:   true,
		SearchLimit:    10,
		TimeoutSeconds: 5,
		Concurrency:    1,
		APIKeys:        map[string]string{"keyed": "k"},
	})
	if got := r.EnabledFor(model.CapabilityTags, nil); len(got) != 1 {
		t.Fatalf("填了 Key 后应恢复搜索: %v", got)
	}
	if !r.List()[0].Ready {
		t.Fatal("填了 Key 且能力激活后应显示就绪")
	}
	if _, err := r.Detail(context.Background(), cand); err != nil {
		t.Fatalf("填了 Key 后详情请求不应被拦截: %v", err)
	}
	fields := r.List()[0].ConfigFields
	if len(fields) != 1 || fields[0].Key != "apiKey" || !fields[0].Configured {
		t.Fatalf("配置弹窗字段异常: %+v", fields)
	}
}

// 达到条数上限后不再请求后续源，前端的"搜索限制"才真正限制联网次数。
func TestSearchStopsAfterLimit(t *testing.T) {
	r := NewRegistry()
	first := newFake("first", "First", model.CapabilityTags)
	for i := 1; i <= 3; i += 1 {
		id := string(rune('0' + i))
		first.results = append(first.results, Candidate{
			ProviderID: "first", ReleaseID: id, Title: "t" + id, Duration: time.Second,
		})
	}
	second := newFake("second", "Second", model.CapabilityTags)
	second.results = []Candidate{{ProviderID: "second", ReleaseID: "1", Title: "t", Duration: time.Second}}
	r.Register(first)
	r.Register(second)
	r.Configure(model.ProvidersSettings{
		Order:          []string{"first", "second"},
		Enabled:        map[string]bool{"first": true, "second": true},
		AllowNetwork:   true,
		SearchLimit:    2,
		TimeoutSeconds: 1,
		Concurrency:    1,
	})

	got, failures := r.Search(context.Background(), Query{Title: "t"}, model.CapabilityTags, nil, 2)
	if len(got) != 2 || len(failures) != 0 {
		t.Fatalf("结果应按上限截断: got=%d failures=%v", len(got), failures)
	}
	if second.called != 0 {
		t.Fatalf("达到上限后不应再请求后续源: called=%d", second.called)
	}
}
