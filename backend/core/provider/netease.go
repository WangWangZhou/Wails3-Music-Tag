package provider

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// netease 走网易云音乐的公开 Web 接口。
//
// 这条路子不需要登录也不需要签名：搜索、歌曲详情、歌词三个接口
// 只要带上 Referer 就能返回 JSON。它的问题是稳定性——接口随平台
// 调整而变化，所以任何一步失败都只影响这个源本身。
//
// 合规前提：只提交歌名/歌手文本，不下载音频；国内源默认关闭，由用户自己打开。
type netease struct {
	http *HTTP
	base string
}

func NewNetease(client *HTTP) *netease {
	return &netease{http: client, base: "https://music.163.com"}
}

func (p *netease) Info() Info {
	return Info{
		ID:           "netease",
		Name:         "网易云音乐",
		Capabilities: []string{model.CapabilityTags, model.CapabilityCover, model.CapabilityLyrics},
		Note:         "公开 Web 接口，仅查询文本信息，不下载音频。默认关闭。",
	}
}

func (p *netease) Configure(c Config) { p.http.SetTimeout(c.Timeout) }

func (p *netease) headers() map[string]string {
	return map[string]string{
		"Referer": "https://music.163.com",
		// 部分接口在没有 appver 时会返回降级结构，带上可保证字段稳定。
		"Cookie": "appver=2.0.2",
	}
}

type neSong struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Name   string `json:"name"`
		PicURL string `json:"picUrl"`
	} `json:"album"`
	Duration int64 `json:"duration"` // 毫秒
}

type neSearch struct {
	Result struct {
		Songs []neSong `json:"songs"`
	} `json:"result"`
}

func (p *netease) Search(ctx context.Context, q Query, limit int) ([]Candidate, error) {
	// 网易云的搜索词把歌手一起放进去命中率更高，专辑名放进去反而会变差。
	term := strings.TrimSpace(strings.Join(nonEmpty(q.Title, q.Artist), " "))
	if term == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 30 {
		limit = 15
	}

	endpoint := fmt.Sprintf("%s/api/search/get/web?csrf_token=&s=%s&type=1&offset=0&total=true&limit=%d",
		p.base, url.QueryEscape(term), limit)

	var resp neSearch
	if err := p.http.GetJSON(ctx, "netease", endpoint, p.headers(), &resp); err != nil {
		return nil, err
	}

	out := make([]Candidate, 0, len(resp.Result.Songs))
	for _, s := range resp.Result.Songs {
		if s.ID == 0 || strings.TrimSpace(s.Name) == "" {
			continue
		}
		artist := joinParts(artistNames(s.Artists), " / ")
		out = append(out, Candidate{
			ProviderID: "netease",
			ReleaseID:  fmt.Sprintf("%d", s.ID),
			Title:      s.Name,
			Artist:     artist,
			Album:      s.Album.Name,
			Duration:   time.Duration(s.Duration) * time.Millisecond,
			HasCover:   s.Album.PicURL != "",
			HasLyrics:  true, // 歌词接口按 ID 查询，绝大多数歌曲都有
			CoverURL:   s.Album.PicURL,
		})
	}
	return out, nil
}

type neSongDetail struct {
	Songs []neSong `json:"songs"`
}

func (p *netease) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	detail := &Detail{
		Tags: model.TagFields{Title: c.Title, Artist: c.Artist, Album: c.Album},
	}

	// 1) 歌曲详情拿封面与更完整的字段。
	endpoint := fmt.Sprintf("%s/api/song/detail/?id=%s&ids=%%5B%s%%5D",
		p.base, url.PathEscape(c.ReleaseID), url.PathEscape(c.ReleaseID))
	var sd neSongDetail
	if err := p.http.GetJSON(ctx, "netease", endpoint, p.headers(), &sd); err == nil && len(sd.Songs) > 0 {
		s := sd.Songs[0]
		if s.Album.Name != "" {
			detail.Tags.Album = s.Album.Name
		}
		if s.Name != "" {
			detail.Tags.Title = s.Name
		}
		if artist := joinParts(artistNames(s.Artists), " / "); artist != "" {
			detail.Tags.Artist = artist
		}
		if s.Album.PicURL != "" {
			if data, mime, err := fetchImage(ctx, p.http, "netease", s.Album.PicURL); err == nil {
				detail.Cover = data
				detail.CoverMIME = mime
			}
		}
	}

	// 2) 歌词。取不到不算失败：标签与封面已经拿到了。
	if text := p.lyrics(ctx, c.ReleaseID); text != "" {
		detail.Lyrics = text
	}
	return detail, nil
}

func (p *netease) lyrics(ctx context.Context, id string) string {
	endpoint := fmt.Sprintf("%s/api/song/lyric?id=%s&lv=1&kv=1&tv=-1", p.base, url.PathEscape(id))
	var resp struct {
		LRC struct {
			Lyric string `json:"lyric"`
		} `json:"lrc"`
	}
	if err := p.http.GetJSON(ctx, "netease", endpoint, p.headers(), &resp); err != nil {
		return ""
	}
	return strings.TrimSpace(resp.LRC.Lyric)
}

// artistNames 抽出网易云的歌手名列表。
func artistNames(items []struct {
	Name string `json:"name"`
}) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Name)
	}
	return out
}

func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}
