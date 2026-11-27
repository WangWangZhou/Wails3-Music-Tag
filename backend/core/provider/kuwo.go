package provider

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// kuwo 走酷我音乐的公开搜索接口。
//
// 两个特殊之处：
//  1. 返回的是"单引号伪 JSON"，必须先归一化才能解析（见 kuwo_json.go）；
//  2. 歌词接口已 301 不可用，所以能力声明里没有歌词——与其假装能取，
//     不如让界面直接不显示这个入口。
type kuwo struct {
	http    *HTTP
	base    string
	imgBase string
}

func NewKuwo(client *HTTP) *kuwo {
	return &kuwo{
		http:    client,
		base:    "https://search.kuwo.cn",
		imgBase: "https://img1.kuwo.cn",
	}
}

func (p *kuwo) Info() Info {
	return Info{
		ID:           "kuwo",
		Name:         "酷我音乐",
		Capabilities: []string{model.CapabilityTags, model.CapabilityCover},
		Note:         "公开 Web 接口，歌词接口已停用，只提供标签与封面。默认关闭。",
	}
}

func (p *kuwo) Configure(c Config) { p.http.SetTimeout(c.Timeout) }

type kuwoItem struct {
	SongName string `json:"SONGNAME"`
	Artist   string `json:"ARTIST"`
	Album    string `json:"ALBUM"`
	MusicRID string `json:"MUSICRID"`
	Duration string `json:"DURATION"`
	AlbumPic string `json:"web_albumpic_short"`
}

func (p *kuwo) Search(ctx context.Context, q Query, limit int) ([]Candidate, error) {
	term := strings.TrimSpace(strings.Join(nonEmpty(q.Title, q.Artist), " "))
	if term == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 30 {
		limit = 15
	}

	endpoint := fmt.Sprintf("%s/r.s?all=%s&ft=music&itemset=web_2013&client=kt&pn=0&rn=%d&rformat=json&encoding=utf8",
		p.base, url.QueryEscape(term), limit)

	body, err := p.http.Get(ctx, "kuwo", endpoint, nil)
	if err != nil {
		return nil, err
	}
	items, err := parseKuwoList(string(body))
	if err != nil {
		return nil, Fail(KindBadResponse, "kuwo", "返回格式无法解析", err)
	}

	out := make([]Candidate, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.SongName) == "" || strings.TrimSpace(item.MusicRID) == "" {
			continue
		}
		var cover string
		if item.AlbumPic != "" {
			cover = p.imgBase + "/star/albumcover/" + strings.TrimPrefix(item.AlbumPic, "/")
		}
		out = append(out, Candidate{
			ProviderID: "kuwo",
			ReleaseID:  item.MusicRID,
			Title:      item.SongName,
			Artist:     item.Artist,
			Album:      item.Album,
			Duration:   time.Duration(parseIntSafe(item.Duration)) * time.Second,
			HasCover:   cover != "",
			CoverURL:   cover,
		})
	}
	return out, nil
}

func (p *kuwo) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	detail := &Detail{
		Tags: model.TagFields{Title: c.Title, Artist: c.Artist, Album: c.Album},
	}
	if c.CoverURL != "" {
		if data, mime, err := fetchImage(ctx, p.http, "kuwo", c.CoverURL); err == nil {
			detail.Cover = data
			detail.CoverMIME = mime
		}
	}
	return detail, nil
}

// 编译期断言。
var _ Provider = (*kuwo)(nil)

// 便于测试里替换地址。
func (p *kuwo) setBase(base, img string) {
	p.base = base
	p.imgBase = img
}

// unescapeHTML 是 kuwo 响应预处理的一部分：歌名里的 &amp; 之类
// 必须先还原，否则归一化时会把它当成普通字符写进标签。
func unescapeHTML(s string) string { return html.UnescapeString(s) }
