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

// iTunes 通过 Apple 的公开搜索接口取标签与封面。
//
// 优点是不需要 Key、覆盖中文与日文曲库、封面质量稳定；
// 缺点是接口按地区分库（country 参数），国内曲库建议用 CN。
type iTunes struct {
	http    *HTTP
	base    string
	country string
}

func NewITunes(client *HTTP) *iTunes {
	return &iTunes{http: client, base: "https://itunes.apple.com", country: "CN"}
}

func (p *iTunes) Info() Info {
	return Info{
		ID:           "itunes",
		Name:         "iTunes Search",
		Capabilities: []string{model.CapabilityTags, model.CapabilityCover},
		Note:         "Apple 公开搜索接口，按国家/地区分库，无需 Key。",
	}
}

func (p *iTunes) Configure(c Config) { p.http.SetTimeout(c.Timeout) }

type itunesResponse struct {
	ResultCount int            `json:"resultCount"`
	Results     []itunesResult `json:"results"`
}

type itunesResult struct {
	TrackID        int64  `json:"trackId"`
	TrackName      string `json:"trackName"`
	ArtistName     string `json:"artistName"`
	CollectionName string `json:"collectionName"`
	ReleaseDate    string `json:"releaseDate"`
	TrackNumber    int    `json:"trackNumber"`
	TrackCount     int    `json:"trackCount"`
	DiscNumber     int    `json:"discNumber"`
	TrackTimeMs    int64  `json:"trackTimeMillis"`
	Genre          string `json:"primaryGenreName"`
	ArtworkURL     string `json:"artworkUrl100"`
}

func (p *iTunes) Search(ctx context.Context, q Query, limit int) ([]Candidate, error) {
	term := strings.TrimSpace(q.Title + " " + q.Artist)
	if term == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 15
	}

	endpoint := fmt.Sprintf("%s/search?term=%s&media=music&entity=song&limit=%d&country=%s",
		p.base, url.QueryEscape(term), limit, p.country)

	var resp itunesResponse
	if err := p.http.GetJSON(ctx, "itunes", endpoint, nil, &resp); err != nil {
		return nil, err
	}

	out := make([]Candidate, 0, len(resp.Results))
	for _, r := range resp.Results {
		if r.TrackID == 0 || strings.TrimSpace(r.TrackName) == "" {
			continue
		}
		out = append(out, Candidate{
			ProviderID:  "itunes",
			ReleaseID:   strconv.FormatInt(r.TrackID, 10),
			Title:       r.TrackName,
			Artist:      r.ArtistName,
			Album:       r.CollectionName,
			TrackNumber: r.TrackNumber,
			Duration:    time.Duration(r.TrackTimeMs) * time.Millisecond,
			HasCover:    r.ArtworkURL != "",
			CoverURL:    artworkSize(r.ArtworkURL, 600),
		})
	}
	return out, nil
}

// Detail 用 lookup 再取一次：搜索结果里的字段够用，但重新查询能拿到
// 最新的封面地址，也避免把整个搜索结果塞进候选结构。
func (p *iTunes) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	endpoint := fmt.Sprintf("%s/lookup?id=%s&country=%s", p.base, url.QueryEscape(c.ReleaseID), p.country)
	var resp itunesResponse
	if err := p.http.GetJSON(ctx, "itunes", endpoint, nil, &resp); err != nil {
		return nil, err
	}
	if len(resp.Results) == 0 {
		return nil, Fail(KindNotFound, "itunes", "该记录已从 iTunes 下架", nil)
	}

	r := resp.Results[0]
	detail := &Detail{
		Tags: model.TagFields{
			Title:       r.TrackName,
			Artist:      r.ArtistName,
			Album:       r.CollectionName,
			Genre:       r.Genre,
			Year:        yearOf(r.ReleaseDate),
			TrackNumber: r.TrackNumber,
			TrackTotal:  r.TrackCount,
			DiscNumber:  r.DiscNumber,
		},
	}

	// 候选里已经有换好尺寸的封面地址时优先用它：
	// 搜索阶段拿到的地址与 lookup 返回的是同一张图，不必重算一次。
	cover := c.CoverURL
	if cover == "" {
		cover = artworkSize(r.ArtworkURL, 1200)
	}
	if cover != "" {
		// 封面取不到不算失败：标签已经拿到了，用户仍可只应用标签。
		if data, mime, err := fetchImage(ctx, p.http, "itunes", cover); err == nil {
			detail.Cover = data
			detail.CoverMIME = mime
		}
	}
	return detail, nil
}

// artworkSize 把 Apple 的 100x100 缩略图地址换成指定尺寸。
// 原地址形如 .../100x100bb.jpg，尺寸段同时出现在文件名里。
func artworkSize(raw string, size int) string {
	if raw == "" {
		return ""
	}
	dims := fmt.Sprintf("%dx%d", size, size)
	return strings.ReplaceAll(raw, "100x100", dims)
}

func yearOf(date string) int {
	if len(date) < 4 {
		return 0
	}
	year, err := strconv.Atoi(date[:4])
	if err != nil || year < 1000 || year > 3000 {
		return 0
	}
	return year
}
