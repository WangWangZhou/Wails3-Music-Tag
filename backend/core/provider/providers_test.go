package provider

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// jpegBytes 是最小的合法 JPEG 头，供封面嗅探使用。
var jpegBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}

func newTestHTTP(t *testing.T) *HTTP {
	t.Helper()
	h := NewHTTP(3e9, nil)
	h.SetAttempts(1)
	return h
}

func TestITunesSearchAndDetail(t *testing.T) {
	var gotLookup string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/search"):
			if !strings.Contains(r.URL.RawQuery, "country=CN") {
				t.Errorf("应按地区查询: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"resultCount":1,"results":[
				{"trackId":123,"trackName":"夜曲","artistName":"周杰伦","collectionName":"十一月的萧邦",
				 "releaseDate":"2005-11-01T08:00:00Z","trackNumber":1,"trackCount":12,"discNumber":1,
				 "trackTimeMillis":226000,"primaryGenreName":"Pop","artworkUrl100":"http://img/100x100bb.jpg"}]}`))
		case strings.HasPrefix(r.URL.Path, "/lookup"):
			gotLookup = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"resultCount":1,"results":[
				{"trackId":123,"trackName":"夜曲","artistName":"周杰伦","collectionName":"十一月的萧邦",
				 "releaseDate":"2005-11-01T08:00:00Z","trackNumber":1,"trackCount":12,"discNumber":1,
				 "trackTimeMillis":226000,"primaryGenreName":"Pop","artworkUrl100":"http://img/100x100bb.jpg"}]}`))
		case strings.HasPrefix(r.URL.Path, "/cover"):
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpegBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewITunes(newTestHTTP(t))
	p.base = srv.URL

	cands, err := p.Search(context.Background(), Query{Title: "夜曲", Artist: "周杰伦"}, 5)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if len(cands) != 1 || cands[0].ReleaseID != "123" {
		t.Fatalf("候选异常: %+v", cands)
	}
	if cands[0].CoverURL != "http://img/600x600bb.jpg" {
		t.Fatalf("封面地址未换尺寸: %q", cands[0].CoverURL)
	}
	if cands[0].Duration.Seconds() != 226 {
		t.Fatalf("时长解析错误: %v", cands[0].Duration)
	}

	// 把封面地址指向测试服务器，验证下载与 MIME 嗅探。
	cands[0].CoverURL = srv.URL + "/cover"
	detail, err := p.Detail(context.Background(), cands[0])
	if err != nil {
		t.Fatalf("取详情失败: %v", err)
	}
	if detail.CoverMIME != "image/jpeg" || len(detail.Cover) == 0 {
		t.Fatalf("封面异常: mime=%q len=%d", detail.CoverMIME, len(detail.Cover))
	}
	if detail.Tags.Year != 2005 || detail.Tags.TrackTotal != 12 {
		t.Fatalf("标签解析错误: %+v", detail.Tags)
	}
	if !strings.Contains(gotLookup, "id=123") {
		t.Fatalf("详情应走 lookup: %s", gotLookup)
	}
}

func TestNeteaseSearchAndDetail(t *testing.T) {
	var referer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		referer = r.Header.Get("Referer")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/search"):
			_, _ = w.Write([]byte(`{"result":{"songs":[
				{"id":42,"name":"夜曲","duration":226000,
				 "artists":[{"name":"周杰伦"}],
				 "album":{"name":"十一月的萧邦","picUrl":"` + srvURLPlaceholder + `/cover.jpg"}}]}}`))
		case strings.HasPrefix(r.URL.Path, "/api/song/detail"):
			_, _ = w.Write([]byte(`{"songs":[
				{"id":42,"name":"夜曲","duration":226000,
				 "artists":[{"name":"周杰伦"}],
				 "album":{"name":"十一月的萧邦","picUrl":"` + srvURLPlaceholder + `/cover.jpg"}}]}`))
		case strings.HasPrefix(r.URL.Path, "/api/song/lyric"):
			_, _ = w.Write([]byte(`{"lrc":{"lyric":"[00:12.00]一群嗜血的蚂蚁"}}`))
		case strings.HasPrefix(r.URL.Path, "/cover.jpg"):
			_, _ = w.Write(jpegBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewNetease(newTestHTTP(t))
	p.base = srv.URL

	// 响应模板里的封面地址需要一个已知的服务器地址，先赋值再发请求。
	srvURLPlaceholder = srv.URL

	cands, err := p.Search(context.Background(), Query{Title: "夜曲", Artist: "周杰伦"}, 5)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if len(cands) != 1 || cands[0].ReleaseID != "42" {
		t.Fatalf("候选异常: %+v", cands)
	}
	if referer != "https://music.163.com" {
		t.Fatalf("缺少 Referer: %q", referer)
	}

	detail, err := p.Detail(context.Background(), cands[0])
	if err != nil {
		t.Fatalf("取详情失败: %v", err)
	}
	if detail.Tags.Album != "十一月的萧邦" || detail.Tags.Artist != "周杰伦" {
		t.Fatalf("标签异常: %+v", detail.Tags)
	}
	if !strings.Contains(detail.Lyrics, "一群嗜血的蚂蚁") {
		t.Fatalf("歌词异常: %q", detail.Lyrics)
	}
	if detail.CoverMIME != "image/jpeg" {
		t.Fatalf("封面异常: %q", detail.CoverMIME)
	}
}

func TestKugouTwoStepLyrics(t *testing.T) {
	lyricB64 := base64.StdEncoding.EncodeToString([]byte("[00:12.00]一群嗜血的蚂蚁"))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/song_search_v2":
			w.Header().Set("Content-Type", "application/json")
			// 封面地址指向测试服务器，避免任何真实外网请求。
			_, _ = w.Write([]byte(`{"data":{"lists":[
				{"FileHash":"HASH1","SongName":"夜曲","SingerName":"周杰伦","AlbumName":"十一月的萧邦",
				 "Image":"` + srvURLPlaceholder + `/{size}/cover.jpg","Duration":226}]}}`))
		case "/cover.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpegBytes)
		case "/search":
			w.Header().Set("Content-Type", "application/json")
			// krcs 第一步：只给 id 与 accesskey
			_, _ = w.Write([]byte(`{"candidates":[{"id":"123","accesskey":"KEY"}]}`))
		case "/download":
			w.Header().Set("Content-Type", "application/json")
			// krcs 第二步：返回 base64 歌词
			_, _ = w.Write([]byte(`{"content":"` + lyricB64 + `"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewKugou(newTestHTTP(t))
	p.base = srv.URL
	p.krcs = srv.URL
	srvURLPlaceholder = srv.URL

	cands, err := p.Search(context.Background(), Query{Title: "夜曲", Artist: "周杰伦"}, 5)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if len(cands) != 1 || cands[0].CoverURL != srv.URL+"/400/cover.jpg" {
		t.Fatalf("候选异常: %+v", cands)
	}
	// 让封面地址真正可下载。
	cands[0].CoverURL = srv.URL + "/cover.jpg"

	detail, err := p.Detail(context.Background(), cands[0])
	if err != nil {
		t.Fatalf("取详情失败: %v", err)
	}
	if !strings.Contains(detail.Lyrics, "一群嗜血的蚂蚁") {
		t.Fatalf("两步歌词未取到: %q", detail.Lyrics)
	}
	if detail.CoverMIME != "image/jpeg" {
		t.Fatalf("封面未取到: %q", detail.CoverMIME)
	}
}

func TestLastFMRequiresKey(t *testing.T) {
	p := NewLastFM(newTestHTTP(t))
	p.Configure(Config{Timeout: 3e9})
	if _, err := p.Detail(context.Background(), Candidate{ReleaseID: "x"}); err == nil {
		t.Fatal("没有 Key 时应返回鉴权错误")
	}
	cands, err := p.Search(context.Background(), Query{Title: "夜曲"}, 5)
	if err != nil || cands != nil {
		t.Fatalf("没有 Key 时应安静地返回空: %v %v", cands, err)
	}
}

// srvURLPlaceholder 用于在响应模板里插入测试服务器地址。
var srvURLPlaceholder = "http://placeholder"

func TestCoverArtWithoutURL(t *testing.T) {
	p := NewCoverArt(newTestHTTP(t))
	if _, err := p.Detail(context.Background(), Candidate{}); err == nil {
		t.Fatal("没有封面地址时应报错")
	}
	cands, err := p.Search(context.Background(), Query{Title: "x"}, 5)
	if err != nil || cands != nil {
		t.Fatal("Cover Art Archive 不提供搜索，应返回空")
	}
}

func TestMusicBrainzSearchURL(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query().Get("query")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"recordings":[
			{"id":"rec-1","title":"夜曲","length":226000,"score":100,
			 "artist-credit":[{"name":"周杰伦"}],
			 "releases":[{"id":"rel-1","title":"十一月的萧邦","date":"2005-11-01"}]}]}`))
	}))
	defer srv.Close()

	p := NewMusicBrainz(newTestHTTP(t))
	p.base = srv.URL
	p.caaBase = srv.URL + "/caa"

	cands, err := p.Search(context.Background(), Query{Title: "夜曲", Artist: "周杰伦"}, 5)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if !strings.Contains(query, `recording:"夜曲"`) || !strings.Contains(query, `artist:"周杰伦"`) {
		t.Fatalf("查询语句应限定字段: %q", query)
	}
	if len(cands) != 1 || cands[0].Album != "十一月的萧邦" || cands[0].Year != 2005 {
		t.Fatalf("候选异常: %+v", cands)
	}
	if cands[0].CoverURL != srv.URL+"/caa/release/rel-1/front-500" {
		t.Fatalf("封面地址异常: %q", cands[0].CoverURL)
	}
}
