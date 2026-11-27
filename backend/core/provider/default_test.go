package provider

import (
	"testing"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/settings"
)

// TestBuiltinRateIntervalsMatchInfo 校验节流表与各源自述的限速一致。
//
// 两处都写间隔是重复的，但重复的代价远小于漏写：MusicBrainz 官方要求
// 1 次/秒，漏了不会报错，只会在一段时间后被封 IP，现象是"这个源突然空了"。
func TestBuiltinRateIntervalsMatchInfo(t *testing.T) {
	for _, b := range builtins {
		client := NewHTTP(time.Second, nil)
		p := b.new(client)
		info := p.Info()

		if info.ID != b.id {
			t.Errorf("builtin 标识 %q 与 Info().ID %q 不一致", b.id, info.ID)
		}
		if info.RateInterval != b.interval {
			t.Errorf("%s: 节流间隔 %v 与 Info().RateInterval %v 不一致",
				b.id, b.interval, info.RateInterval)
		}
		if len(info.Capabilities) == 0 {
			t.Errorf("%s: 未声明任何能力", b.id)
		}
	}
}

// TestDefaultRegistryHasAllBuiltins 确认九个源都注册成功且默认全部启用。
// "少注册一个"是纯手工错误，只会在用户反馈"某个源搜不到"时被发现。
func TestDefaultRegistryHasAllBuiltins(t *testing.T) {
	r := DefaultRegistry()
	list := r.List()

	if len(list) != len(builtins) {
		t.Fatalf("注册表里有 %d 个源，期望 %d 个", len(list), len(builtins))
	}

	seen := map[string]bool{}
	for _, p := range list {
		seen[p.ID] = true
		if !p.Enabled {
			t.Errorf("%s 默认未启用，Register 应当默认打开", p.ID)
		}
	}
	for _, b := range builtins {
		if !seen[b.id] {
			t.Errorf("源 %s 没有出现在注册表里", b.id)
		}
	}
}

// settings 的能力默认值必须与实际源的声明一致：
// 否则设置页会显示一个源根本做不到的能力，用户开了也没用。
func TestDefaultCapabilitiesMatchProviders(t *testing.T) {
	want := settings.DefaultCapabilities()
	for _, p := range DefaultRegistry().List() {
		declared := map[string]bool{}
		for _, cap := range p.Capabilities {
			declared[cap] = true
		}
		configured := want[p.ID]
		if configured == nil {
			t.Fatalf("源 %s 缺少默认能力配置", p.ID)
		}
		for cap := range declared {
			if _, ok := configured[cap]; !ok {
				t.Errorf("源 %s 的能力 %s 未在默认配置中声明", p.ID, cap)
			}
		}
	}
}
