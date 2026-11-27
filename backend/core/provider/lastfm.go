package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// lastFM 只补标签（流派、专辑），不提供封面。
//
// Last.fm 在 2019 年前后移除了 API 中的专辑图，现在返回的 image 是占位图，
// 所以这里不做封面。API Key 必须由使用者自行申请，不能内置。
type lastFM struct {
	http   *HTTP
	base   string
	apiKey string
}

func NewLastFM(client *HTTP) *lastFM {
	return &lastFM{http: client, base: "https://ws.audioscrobbler.com/2.0/"}
}

func (p *lastFM) Info() Info {
	return Info{
		ID:           "lastfm",
		Name:         "Last.fm",
		Capabilities: []string{model.CapabilityTags},
		NeedsKey:     true,
		Note:         "需要自行申请 API Key；只提供流派与专辑信息，不含封面。",
	}
}

func (p *lastFM) Configure(c Config) {
	p.apiKey = strings.TrimSpace(c.APIKey)
	p.http.SetTimeout(c.Timeout)
}

type lastFMTrack struct {
	Name   string `json:"name"`
	Artist string `json:"artist"`
	MBID   string `json:"mbid"`
}

type lastFMSearch struct {
	Results struct {
		TrackMatches struct {
			Track []lastFMTrack `json:"track"`
		} `json:"trackmatches"`
	} `json:"results"`
}

func (p *lastFM) Search(ctx context.Context, q Query, limit int) ([]Candidate, error) {
	if p.apiKey == "" {
		return nil, nil
	}
	if strings.TrimSpace(q.Title) == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 15
	}

	params := url.Values{}
	params.Set("method", "track.search")
	params.Set("track", q.Title)
	if q.Artist != "" {
		params.Set("artist", q.Artist)
	}
	params.Set("api_key", p.apiKey)
	params.Set("format", "json")
	params.Set("limit", strconv.Itoa(limit))

	var resp lastFMSearch
	if err := p.http.GetJSON(ctx, "lastfm", p.base+"?"+params.Encode(), nil, &resp); err != nil {
		return nil, err
	}

	out := make([]Candidate, 0, len(resp.Results.TrackMatches.Track))
	for _, t := range resp.Results.TrackMatches.Track {
		if strings.TrimSpace(t.Name) == "" {
			continue
		}
		// MBID 优先当发布 ID：有它才能精确取详情；没有时退回"歌手|歌名"。
		releaseID := t.MBID
		if releaseID == "" {
			releaseID = strings.TrimSpace(t.Artist) + "|" + strings.TrimSpace(t.Name)
		}
		out = append(out, Candidate{
			ProviderID: "lastfm",
			ReleaseID:  releaseID,
			Title:      t.Name,
			Artist:     t.Artist,
		})
	}
	return out, nil
}

type lastFMInfo struct {
	Track struct {
		Name  string `json:"name"`
		Album struct {
			Title string `json:"title"`
		} `json:"album"`
		Toptags struct {
			Tag []struct {
				Name string `json:"name"`
			} `json:"tag"`
		} `json:"toptags"`
	} `json:"track"`
}

func (p *lastFM) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	if p.apiKey == "" {
		return nil, Fail(KindAuth, "lastfm", "未配置 Last.fm API Key", nil)
	}

	params := url.Values{}
	params.Set("method", "track.getInfo")
	params.Set("api_key", p.apiKey)
	params.Set("format", "json")
	if strings.Contains(c.ReleaseID, "|") {
		parts := strings.SplitN(c.ReleaseID, "|", 2)
		params.Set("artist", parts[0])
		params.Set("track", parts[1])
	} else if c.ReleaseID != "" {
		params.Set("mbid", c.ReleaseID)
	} else {
		params.Set("artist", c.Artist)
		params.Set("track", c.Title)
	}

	var resp lastFMInfo
	if err := p.http.GetJSON(ctx, "lastfm", p.base+"?"+params.Encode(), nil, &resp); err != nil {
		return nil, err
	}

	tags := model.TagFields{
		Title:  firstNonEmpty(resp.Track.Name, c.Title),
		Artist: c.Artist,
		Album:  resp.Track.Album.Title,
	}
	// 流派取第一个标签：Last.fm 的标签是用户众包，第一个通常是"最像"的。
	if len(resp.Track.Toptags.Tag) > 0 {
		tags.Genre = strings.Title(strings.ToLower(resp.Track.Toptags.Tag[0].Name))
	}

	return &Detail{Tags: tags}, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// 编译期断言。
var _ Provider = (*lastFM)(nil)
