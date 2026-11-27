package provider

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// fakeProvider 是可控的假源，用来验证注册表行为而不依赖网络。
type fakeProvider struct {
	info    Info
	results []Candidate
	err     error
	called  int
	detail  *Detail
	config  Config
}

func (f *fakeProvider) Info() Info { return f.info }

func (f *fakeProvider) Search(context.Context, Query, int) ([]Candidate, error) {
	f.called++
	if f.err != nil {
		return nil, f.err
	}
	return f.results, nil
}

func (f *fakeProvider) Detail(context.Context, Candidate) (*Detail, error) {
	if f.detail != nil {
		return f.detail, nil
	}
	return &Detail{}, nil
}

func (f *fakeProvider) Configure(c Config) { f.config = c }

func newFake(id, name string, caps ...string) *fakeProvider {
	return &fakeProvider{info: Info{ID: id, Name: name, Capabilities: caps}}
}

func TestNormalizeStripsVersionNoise(t *testing.T) {
	cases := map[string]string{
		"夜曲 (Live)":          "夜曲",
		"夜曲【现场版】":            "夜曲",
		"Hello [Remastered]": "hello",
		"ＡＢＣ　Ｄｅｆ":            "abc def",
		"Guns N' Roses":      "guns n' roses",
		"Song feat. Someone": "song",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSimilarity(t *testing.T) {
	if Similarity("夜曲", "夜曲") != 1 {
		t.Fatal("完全相同的文本相似度应为 1")
	}
	if sim := Similarity("夜曲", "夜曲 (Live)"); sim < 0.8 {
		t.Fatalf("包含关系相似度应较高: %f", sim)
	}
	if sim := Similarity("夜曲", "稻香"); sim > 0.3 {
		t.Fatalf("无关文本相似度应很低: %f", sim)
	}
}

func TestScorePrefersRightArtist(t *testing.T) {
	q := Query{Title: "夜曲", Artist: "周杰伦", Duration: 226 * time.Second}

	right := model.MatchCandidate{Title: "夜曲", Artist: "周杰伦", DurationSec: 227}
	wrong := model.MatchCandidate{Title: "夜曲", Artist: "张学友", DurationSec: 227}

	if Score(q, right) <= Score(q, wrong) {
		t.Fatalf("艺术家匹配的候选应得分更高: right=%f wrong=%f", Score(q, right), Score(q, wrong))
	}
}

func TestScoreWithoutArtistShiftsWeight(t *testing.T) {
	q := Query{Title: "夜曲"}
	c := model.MatchCandidate{Title: "夜曲", Artist: "随便谁"}
	// 查询里没有艺术家时，不该因为艺术家字段不匹配就扣分。
	if Score(q, c) < 0.9 {
		t.Fatalf("无艺术家查询的得分偏低: %f", Score(q, c))
	}
}

func TestMergeDedupesWithProvenance(t *testing.T) {
	in := []model.MatchCandidate{
		{ProviderID: "musicbrainz", ProviderName: "MusicBrainz", Title: "夜曲", Artist: "周杰伦", DurationSec: 226, Score: 0.9},
		{ProviderID: "itunes", ProviderName: "iTunes", Title: "夜曲", Artist: "周杰伦", DurationSec: 227, Score: 0.8, HasCover: true},
		{ProviderID: "netease", ProviderName: "网易云音乐", Title: "夜曲 (Live)", Artist: "周杰伦", DurationSec: 300, Score: 0.7},
	}

	got := Merge(in)
	if len(got) != 2 {
		t.Fatalf("应合并为 2 条（现场版时长不同）: %d", len(got))
	}
	if got[0].ProviderID != "musicbrainz" {
		t.Fatalf("第一条应是分数最高的: %+v", got[0])
	}
	if len(got[0].Provenance) != 2 {
		t.Fatalf("应记录两个来源: %v", got[0].Provenance)
	}
	// 能力标记不做并集：代表项本身没有封面，就不能显示有封面。
	if got[0].HasCover {
		t.Fatal("合并后不应凭空获得封面能力")
	}
}

func TestLimiterHonoursContext(t *testing.T) {
	limiter := NewLimiter(300 * time.Millisecond)
	if err := limiter.Wait(context.Background()); err != nil {
		t.Fatalf("首次请求不应等待: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := limiter.Wait(ctx)
	if err == nil {
		t.Fatal("并发等待应被超时打断")
	}
	if time.Since(start) > 250*time.Millisecond {
		t.Fatalf("取消响应过慢: %v", time.Since(start))
	}
}

func TestRegistrySearchDegrades(t *testing.T) {
	reg := NewRegistry()
	good := newFake("good", "好源", model.CapabilityTags)
	good.results = []Candidate{{
		ProviderID: "good", ReleaseID: "1", Title: "夜曲", Artist: "周杰伦", Duration: 226 * time.Second,
	}}
	bad := newFake("bad", "坏源", model.CapabilityTags)
	bad.err = Fail(KindTimeout, "bad", "请求超时", nil)
	reg.Register(bad)
	reg.Register(good)

	res, failures := reg.Search(context.Background(), Query{Title: "夜曲"}, model.CapabilityTags, nil, 10)
	if len(res) != 1 {
		t.Fatalf("好源的结果应照常返回: %+v", res)
	}
	if len(failures) != 1 || failures[0].Code != model.CodeNetwork {
		t.Fatalf("应记录坏源失败: %+v", failures)
	}
}

func TestRegistrySkipsProviderWithoutKey(t *testing.T) {
	reg := NewRegistry()
	p := newFake("lastfm", "Last.fm", model.CapabilityTags)
	p.info.NeedsKey = true
	reg.Register(p)

	if got := reg.EnabledIDs(nil); len(got) != 0 {
		t.Fatalf("缺 Key 的源应被跳过: %v", got)
	}

	reg.Configure(model.ProvidersSettings{Order: []string{"lastfm"}, Enabled: map[string]bool{"lastfm": true}, LastFMAPIKey: "k", TimeoutSeconds: 5, Concurrency: 2, AllowNetwork: true})
	if got := reg.EnabledIDs(nil); len(got) != 1 {
		t.Fatalf("填了 Key 之后应参与检索: %v", got)
	}
	if p.config.APIKey != "k" {
		t.Fatalf("Key 未下发到源: %+v", p.config)
	}
}

func TestRegistryRespectsNetworkSwitch(t *testing.T) {
	reg := NewRegistry()
	p := newFake("x", "X", model.CapabilityTags)
	reg.Register(p)
	reg.Configure(model.ProvidersSettings{AllowNetwork: false, Enabled: map[string]bool{"x": true}})

	res, failures := reg.Search(context.Background(), Query{Title: "a"}, model.CapabilityTags, nil, 5)
	if len(res) != 0 || len(failures) != 1 {
		t.Fatalf("关闭联网时不应发出请求: res=%v failures=%v", res, failures)
	}
	if p.called != 0 {
		t.Fatal("关闭联网时源不应被调用")
	}
}

func TestRegistryDetailReturnsProviderError(t *testing.T) {
	reg := NewRegistry()
	cand := model.MatchCandidate{ID: "ghost:1", ProviderID: "ghost"}
	_, err := reg.Detail(context.Background(), cand)
	if err == nil {
		t.Fatal("未注册的源应返回错误")
	}
	var pe *Error
	if !errors.As(err, &pe) || pe.Kind != KindUnsupported {
		t.Fatalf("错误应分类为 unsupported: %v", err)
	}
}

func TestCandidateIDRoundTrip(t *testing.T) {
	id := candidateID("kugou", "HASH123")
	if got := releaseIDOf(id); got != "HASH123" {
		t.Fatalf("releaseID 解析错误: %q", got)
	}
	withCover := id + releaseSeparator + "https://img.example/a.jpg"
	if got := coverURLOf(withCover); got != "https://img.example/a.jpg" {
		t.Fatalf("封面地址解析错误: %q", got)
	}
	if got := releaseIDOf(withCover); got != "HASH123" {
		t.Fatalf("带封面地址时 releaseID 解析错误: %q", got)
	}
}
