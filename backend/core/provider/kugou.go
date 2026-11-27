package provider

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// kugou 走酷狗音乐的公开 Web 接口：搜索给标签与封面，歌词分两步取。
//
// 歌词为什么分两步：krcs 的 search 只给 id 与 accesskey，必须再拿
// 这两个值请求 download 才返回 base64 内容。少一步就只有空字符串，
// 而且接口不会报错——这是最容易误判"该源没有歌词"的地方。
type kugou struct {
	http *HTTP
	base string
	krcs string
}

func NewKugou(client *HTTP) *kugou {
	return &kugou{
		http: client,
		base: "https://songsearch.kugou.com",
		krcs: "https://krcs.kugou.com",
	}
}

func (p *kugou) Info() Info {
	return Info{
		ID:           "kugou",
		Name:         "酷狗音乐",
		Capabilities: []string{model.CapabilityTags, model.CapabilityCover, model.CapabilityLyrics},
		Note:         "公开 Web 接口，仅查询文本、封面与歌词。默认关闭。",
	}
}

func (p *kugou) Configure(c Config) { p.http.SetTimeout(c.Timeout) }

type kugouList struct {
	FileHash   string `json:"FileHash"`
	SongName   string `json:"SongName"`
	SingerName string `json:"SingerName"`
	AlbumName  string `json:"AlbumName"`
	AlbumID    string `json:"AlbumID"`
	Image      string `json:"Image"`
	Duration   int    `json:"Duration"` // 秒
}

func (p *kugou) Search(ctx context.Context, q Query, limit int) ([]Candidate, error) {
	term := strings.TrimSpace(strings.Join(nonEmpty(q.Title, q.Artist), " "))
	if term == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 30 {
		limit = 15
	}

	endpoint := fmt.Sprintf("%s/song_search_v2?keyword=%s&page=1&pagesize=%d"+
		"&platform=WebFilter&userid=0&clientver=2000&iscorrection=1&privilege_filter=0&filter=10&appid=1014",
		p.base, url.QueryEscape(term), limit)

	var resp struct {
		Data struct {
			Lists []kugouList `json:"lists"`
		} `json:"data"`
	}
	if err := p.http.GetJSON(ctx, "kugou", endpoint, nil, &resp); err != nil {
		return nil, err
	}

	out := make([]Candidate, 0, len(resp.Data.Lists))
	for _, item := range resp.Data.Lists {
		if item.FileHash == "" || strings.TrimSpace(item.SongName) == "" {
			continue
		}
		out = append(out, Candidate{
			ProviderID: "kugou",
			ReleaseID:  item.FileHash,
			Title:      item.SongName,
			Artist:     item.SingerName,
			Album:      item.AlbumName,
			Duration:   time.Duration(item.Duration) * time.Second,
			HasCover:   item.Image != "",
			HasLyrics:  true,
			// 封面地址里带 {size} 占位符，取大图要替换掉。
			CoverURL: strings.ReplaceAll(item.Image, "{size}", "400"),
		})
	}
	return out, nil
}

func (p *kugou) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	detail := &Detail{
		Tags:   model.TagFields{Title: c.Title, Artist: c.Artist, Album: c.Album},
		Lyrics: p.lyrics(ctx, c),
	}

	if c.CoverURL != "" {
		if data, mime, err := fetchImage(ctx, p.http, "kugou", c.CoverURL); err == nil {
			detail.Cover = data
			detail.CoverMIME = mime
		}
	}
	if detail.Tags.Title == "" && detail.Lyrics == "" && detail.Cover == nil {
		return nil, Fail(KindNotFound, "kugou", "该记录没有可用信息", nil)
	}
	return detail, nil
}

// lyrics 走 krcs 的 search → download 两步。
func (p *kugou) lyrics(ctx context.Context, c Candidate) string {
	keyword := strings.TrimSpace(c.Title + " " + c.Artist)
	searchURL := fmt.Sprintf("%s/search?ver=1&man=yes&client=mobi&keyword=%s&duration=&hash=%s",
		p.krcs, url.QueryEscape(keyword), url.QueryEscape(c.ReleaseID))

	var found struct {
		Candidates []struct {
			ID        string `json:"id"`
			AccessKey string `json:"accesskey"`
		} `json:"candidates"`
	}
	if err := p.http.GetJSON(ctx, "kugou", searchURL, nil, &found); err != nil {
		return ""
	}
	if len(found.Candidates) == 0 {
		return ""
	}
	first := found.Candidates[0]
	if first.ID == "" || first.AccessKey == "" {
		return ""
	}

	downloadURL := fmt.Sprintf("%s/download?ver=1&client=pc&id=%s&accesskey=%s&fmt=lrc&charset=utf8",
		p.krcs, url.PathEscape(first.ID), url.PathEscape(first.AccessKey))
	var content struct {
		Content string `json:"content"`
	}
	if err := p.http.GetJSON(ctx, "kugou", downloadURL, nil, &content); err != nil {
		return ""
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(content.Content))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// 编译期断言。
var _ Provider = (*kugou)(nil)
