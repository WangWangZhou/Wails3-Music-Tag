package provider

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// MusicBrainz 是开放音乐元数据库，数据质量最高，但没有封面。
// 封面通过 Cover Art Archive 按发行版 ID 取，因此这里把它并进 Info 的能力声明。
//
// 使用限制：官方要求 1 req/s 且 User-Agent 必须带应用标识，违规会被封 IP。
type musicbrainz struct {
	http    *HTTP
	base    string
	caaBase string
}

func NewMusicBrainz(client *HTTP) *musicbrainz {
	return &musicbrainz{
		http:    client,
		base:    "https://musicbrainz.org/ws/2",
		caaBase: "https://coverartarchive.org",
	}
}

func (p *musicbrainz) Info() Info {
	return Info{
		ID:           "musicbrainz",
		Name:         "MusicBrainz",
		Capabilities: []string{model.CapabilityTags, model.CapabilityCover},
		RateInterval: time.Second,
		Note:         "开放元数据库，限速 1 次/秒；封面来自 Cover Art Archive。",
	}
}

func (p *musicbrainz) Configure(c Config) { p.http.SetTimeout(c.Timeout) }

type mbArtistCredit struct {
	Name string `json:"name"`
}

type mbRelease struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Date  string `json:"date"`
}

type mbRecording struct {
	ID           string           `json:"id"`
	Title        string           `json:"title"`
	Length       int64            `json:"length"` // 毫秒
	Score        int              `json:"score"`
	ArtistCredit []mbArtistCredit `json:"artist-credit"`
	Releases     []mbRelease      `json:"releases"`
}

type mbSearchResponse struct {
	Recordings []mbRecording `json:"recordings"`
}

func (p *musicbrainz) Search(ctx context.Context, q Query, limit int) ([]Candidate, error) {
	query := mbQuery(q)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 15
	}

	endpoint := fmt.Sprintf("%s/recording?query=%s&fmt=json&limit=%d",
		p.base, url.QueryEscape(query), limit)

	var resp mbSearchResponse
	if err := p.http.GetJSON(ctx, "musicbrainz", endpoint, nil, &resp); err != nil {
		return nil, err
	}

	out := make([]Candidate, 0, len(resp.Recordings))
	for _, r := range resp.Recordings {
		if r.ID == "" || strings.TrimSpace(r.Title) == "" {
			continue
		}
		c := Candidate{
			ProviderID: "musicbrainz",
			ReleaseID:  r.ID,
			Title:      r.Title,
			Artist:     joinArtistCredit(r.ArtistCredit),
			Duration:   time.Duration(r.Length) * time.Millisecond,
		}
		if len(r.Releases) > 0 {
			c.Album = r.Releases[0].Title
			c.Year = yearOf(r.Releases[0].Date)
			// 搜索阶段就把 Cover Art Archive 的地址拼好：
			// Detail 阶段只有候选本身，拿不到发行版 ID 就只能再搜一次。
			c.CoverURL = p.coverURL(r.Releases[0].ID)
			c.HasCover = c.CoverURL != ""
		}
		out = append(out, c)
	}
	return out, nil
}

func (p *musicbrainz) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	endpoint := fmt.Sprintf("%s/recording/%s?inc=artist-credits+releases&fmt=json",
		p.base, url.PathEscape(c.ReleaseID))

	var rec mbRecording
	if err := p.http.GetJSON(ctx, "musicbrainz", endpoint, nil, &rec); err != nil {
		return nil, err
	}

	detail := &Detail{
		Tags: model.TagFields{
			Title:  rec.Title,
			Artist: joinArtistCredit(rec.ArtistCredit),
		},
	}
	if len(rec.Releases) > 0 {
		detail.Tags.Album = rec.Releases[0].Title
		detail.Tags.Year = yearOf(rec.Releases[0].Date)
	}

	// 封面缺失是常态（不少发行版没上传图），不当成错误。
	coverURL := c.CoverURL
	if coverURL == "" && len(rec.Releases) > 0 {
		coverURL = p.coverURL(rec.Releases[0].ID)
	}
	if coverURL != "" {
		if data, mime, err := fetchImage(ctx, p.http, "musicbrainz", coverURL); err == nil {
			detail.Cover = data
			detail.CoverMIME = mime
		}
	}
	return detail, nil
}

func (p *musicbrainz) coverURL(releaseID string) string {
	if releaseID == "" {
		return ""
	}
	return p.caaBase + "/release/" + url.PathEscape(releaseID) + "/front-500"
}

// mbQuery 用 Lucene 语法限定字段，避免"标题里含歌手名"的模糊匹配把结果带偏。
func mbQuery(q Query) string {
	parts := make([]string, 0, 3)
	if t := strings.TrimSpace(q.Title); t != "" {
		parts = append(parts, `recording:"`+escapeLucene(t)+`"`)
	}
	if a := strings.TrimSpace(q.Artist); a != "" {
		parts = append(parts, `artist:"`+escapeLucene(a)+`"`)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " AND ")
}

func escapeLucene(s string) string {
	// 只转义会破坏查询语法的字符，转义过度会让中文查询也匹配不到。
	replacer := strings.NewReplacer(`"`, `\"`, `\`, `\\`, `:`, `\:`, `(`, `\(`, `)`, `\)`)
	return replacer.Replace(s)
}

func joinArtistCredit(credits []mbArtistCredit) string {
	names := make([]string, 0, len(credits))
	for _, c := range credits {
		if strings.TrimSpace(c.Name) != "" {
			names = append(names, c.Name)
		}
	}
	return strings.Join(names, " / ")
}

// coverArt 是 Cover Art Archive 的独立入口。
//
// 它没有搜索接口，只能按发行版 ID 取图，所以 Search 恒为空：
// 注册它的意义是让用户在设置里看得见"封面来自哪"，而不是假装它能搜。
type coverArt struct {
	http *HTTP
	base string
}

func NewCoverArt(client *HTTP) *coverArt {
	return &coverArt{http: client, base: "https://coverartarchive.org"}
}

func (p *coverArt) Info() Info {
	return Info{
		ID:           "coverart",
		Name:         "Cover Art Archive",
		Capabilities: []string{model.CapabilityCover},
		Note:         "按 MusicBrainz 发行版取封面，本身不提供搜索；关闭 MusicBrainz 时它也没有作用。",
	}
}

func (p *coverArt) Configure(c Config) { p.http.SetTimeout(c.Timeout) }

func (p *coverArt) Search(context.Context, Query, int) ([]Candidate, error) {
	return nil, nil
}

func (p *coverArt) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	if c.CoverURL == "" {
		return nil, Fail(KindNotFound, "coverart", "没有可用的封面地址", nil)
	}
	data, mime, err := fetchImage(ctx, p.http, "coverart", c.CoverURL)
	if err != nil {
		return nil, err
	}
	return &Detail{Cover: data, CoverMIME: mime}, nil
}

// 编译期断言：确保这些源始终满足接口，重构时能立刻发现签名漂移。
var (
	_ Provider = (*musicbrainz)(nil)
	_ Provider = (*coverArt)(nil)
	_ Provider = (*iTunes)(nil)
	_ Provider = (*LRCLIB)(nil)
)

// parseIntSafe 解析可能带空格的数字字段（部分源返回字符串）。
func parseIntSafe(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}
