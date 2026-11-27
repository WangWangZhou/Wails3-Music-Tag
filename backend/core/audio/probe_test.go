package audio

import (
	"os"
	"path/filepath"
	"testing"
)

// TestProbeDir 用手工准备的样本目录做真实探测。
// 样本不入库（版权 + 体积），通过环境变量指定：
//
//	MELOTAG_TEST_AUDIO=testdata/audio/real go test ./backend/core/audio -run TestProbeDir -v
func TestProbeDir(t *testing.T) {
	dir := os.Getenv("MELOTAG_TEST_AUDIO")
	if dir == "" {
		t.Skip("未设置 MELOTAG_TEST_AUDIO，跳过真实样本测试")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取样本目录失败: %v", err)
	}

	checked := 0
	for _, e := range entries {
		if e.IsDir() || !IsSupportedExt(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		format, err := Sniff(path)
		if err != nil {
			t.Errorf("%s: 格式嗅探失败: %v", e.Name(), err)
			continue
		}
		props, err := Probe(path)
		if err != nil {
			t.Errorf("%s: 属性解析失败: %v", e.Name(), err)
			continue
		}
		if props.Duration <= 0 || props.SampleRate <= 0 || props.Channels <= 0 {
			t.Errorf("%s: 属性不完整: %+v", e.Name(), props)
		}
		t.Logf("%s | %s | %.2fs | %dkbps | %dHz | %dch | %dbit",
			e.Name(), format, props.Duration, props.Bitrate, props.SampleRate, props.Channels, props.BitDepth)
		checked++
	}
	if checked == 0 {
		t.Fatal("样本目录里没有可识别的音频文件")
	}
	t.Logf("共验证 %d 个文件", checked)
}
