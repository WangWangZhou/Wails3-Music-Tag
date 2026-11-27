package provider

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// qqMusic 走 QQ 音乐的公开 Web 接口。
//
// 这条路径不需要签名：smartbox 搜索给出歌曲 mid，详情与歌词各有一个
// 只读接口。返回的歌词是 HTML 转义过的，必须解码，否则会写进标签里
// 一堆 &apos;。
type qqMusic struct {
	http *HTTP
	base string
}

func NewQQMusic(client *HTTP) *qqMusic {
	return &qqMusic{http: client, base: "https://c.y.qq.com"}
}

func (p *qqMusic) Info() Info {
	return Info{
		ID:           "qq",
		Name:         "QQ 音乐",
		Capabilities: []string{model.CapabilityTags, model.CapabilityLyrics},
		Note:         "公开 Web 接口，仅查询文本与歌词，不含封面。默认关闭。",
	}
}

func (p *qqMusic) Configure(c Config) { p.http.SetTimeout(c.Timeout) }

func (p *qqMusic) headers() map[string]string {
	return map[string]string{"Referer": "https://y.qq.com/"}
}

type qqSmartbox struct {
	Data struct {
		Song struct {
			ItemList []struct {
				Mid    string `json:"mid"`
				Name   string `json:"name"`
				Singer string `json:"singer"`
			} `json:"itemlist"`
		} `json:"song"`
	} `json:"data"`
}

func (p *qqMusic) Search(ctx context.Context, q Query, limit int) ([]Candidate, error) {
	term := strings.TrimSpace(q.Title)
	if term == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 30 {
		limit = 15
	}

	endpoint := fmt.Sprintf("%s/splcloud/fcgi-bin/smartbox_new.fcg?key=%s&format=json&g_tk=5381"+
		"&inCharset=utf-8&outCharset=utf-8&notice=0&platform=yqq.json&needNewCode=0",
		p.base, url.QueryEscape(term))

	var resp qqSmartbox
	if err := p.http.GetJSON(ctx, "qq", endpoint, p.headers(), &resp); err != nil {
		return nil, err
	}

	out := make([]Candidate, 0, limit)
	for _, item := range resp.Data.Song.ItemList {
		if item.Mid == "" || strings.TrimSpace(item.Name) == "" {
			continue
		}
		out = append(out, Candidate{
			ProviderID: "qq",
			ReleaseID:  item.Mid,
			Title:      item.Name,
			Artist:     item.Singer,
			HasLyrics:  true,
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

type qqSongDetail struct {
	Data []struct {
		Name   string `json:"name"`
		Mid    string `json:"mid"`
		Singer []struct {
			Name string `json:"name"`
		} `json:"singer"`
		Album struct {
			Name string `json:"name"`
			Mid  string `json:"mid"`
		} `json:"album"`
		Interval int `json:"interval"`
	} `json:"data"`
}

func (p *qqMusic) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	detail := &Detail{Tags: model.TagFields{Title: c.Title, Artist: c.Artist}}

	// 1) 单曲详情：补齐专辑与时长。失败不影响歌词。
	endpoint := fmt.Sprintf("%s/v8/fcg-bin/fcg_play_single_song.fcg?songmid=%s&platform=yqq&format=json",
		p.base, url.PathEscape(c.ReleaseID))
	var sd qqSongDetail
	if err := p.http.GetJSON(ctx, "qq", endpoint, p.headers(), &sd); err == nil && len(sd.Data) > 0 {
		s := sd.Data[0]
		if s.Name != "" {
			detail.Tags.Title = s.Name
		}
		names := make([]string, 0, len(s.Singer))
		for _, singer := range s.Singer {
			names = append(names, singer.Name)
		}
		if artist := joinParts(names, " / "); artist != "" {
			detail.Tags.Artist = artist
		}
		detail.Tags.Album = s.Album.Name
	}

	// 2) 歌词。接口返回 HTML 实体，必须解码。
	lyricURL := fmt.Sprintf("%s/lyric/fcgi-bin/fcg_query_lyric_new.fcg?songmid=%s&format=json&nobase64=1&g_tk=5381",
		p.base, url.PathEscape(c.ReleaseID))
	var lyric struct {
		Lyric string `json:"lyric"`
	}
	if err := p.http.GetJSON(ctx, "qq", lyricURL, p.headers(), &lyric); err == nil {
		detail.Lyrics = strings.TrimSpace(html.UnescapeString(lyric.Lyric))
	}

	if detail.Tags.Title == "" && detail.Lyrics == "" {
		return nil, Fail(KindNotFound, "qq", "该记录没有可用信息", nil)
	}
	return detail, nil
}

// 编译期断言。
var _ Provider = (*qqMusic)(nil)
