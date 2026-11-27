package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// LRCLIB 是开放歌词库，无需 Key，同时提供同步（带时间轴）与纯文本歌词。
type LRCLIB struct {
	http *HTTP
	base string
}

func NewLRCLIB(client *HTTP) *LRCLIB {
	return &LRCLIB{http: client, base: "https://lrclib.net/api"}
}

func (p *LRCLIB) Info() Info {
	return Info{
		ID:           "lrclib",
		Name:         "LRCLIB",
		Capabilities: []string{model.CapabilityLyrics},
		Note:         "开放歌词库，只提供歌词，不含标签与封面。",
	}
}

func (p *LRCLIB) Configure(c Config) { p.http.SetTimeout(c.Timeout) }

type lrclibItem struct {
	ID           int64   `json:"id"`
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

func (p *LRCLIB) Search(ctx context.Context, q Query, limit int) ([]Candidate, error) {
	if strings.TrimSpace(q.Title) == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 15
	}

	// 先走精确匹配：带时长能显著减少同名歌曲的误命中。
	if c, err := p.exact(ctx, q); err == nil && c != nil {
		return []Candidate{*c}, nil
	}

	params := url.Values{}
	params.Set("track_name", q.Title)
	if q.Artist != "" {
		params.Set("artist_name", q.Artist)
	}
	endpoint := p.base + "/search?" + params.Encode()

	var items []lrclibItem
	if err := p.http.GetJSON(ctx, "lrclib", endpoint, nil, &items); err != nil {
		return nil, err
	}

	out := make([]Candidate, 0, len(items))
	for _, item := range items {
		if item.Instrumental {
			continue
		}
		if item.SyncedLyrics == "" && item.PlainLyrics == "" {
			continue
		}
		out = append(out, Candidate{
			ProviderID:  "lrclib",
			ReleaseID:   strconv.FormatInt(item.ID, 10),
			Title:       item.TrackName,
			Artist:      item.ArtistName,
			Album:       item.AlbumName,
			Duration:    time.Duration(item.Duration * float64(time.Second)),
			HasLyrics:   true,
			TrackNumber: 0,
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// exact 调 /get 精确接口。命中时直接返回一条候选，
// 比搜索列表更准；未命中（404）时返回 nil 让调用方退回搜索。
func (p *LRCLIB) exact(ctx context.Context, q Query) (*Candidate, error) {
	if q.Title == "" || q.Artist == "" {
		return nil, nil
	}
	params := url.Values{}
	params.Set("track_name", q.Title)
	params.Set("artist_name", q.Artist)
	if q.Album != "" {
		params.Set("album_name", q.Album)
	}
	if q.Duration > 0 {
		params.Set("duration", strconv.Itoa(int(q.Duration.Seconds())))
	}

	var item lrclibItem
	if err := p.http.GetJSON(ctx, "lrclib", p.base+"/get?"+params.Encode(), nil, &item); err != nil {
		// 精确接口的 404 是常态，不作为失败上报。
		return nil, nil
	}
	if item.ID == 0 || (item.SyncedLyrics == "" && item.PlainLyrics == "") {
		return nil, nil
	}
	return &Candidate{
		ProviderID: "lrclib",
		ReleaseID:  strconv.FormatInt(item.ID, 10),
		Title:      item.TrackName,
		Artist:     item.ArtistName,
		Album:      item.AlbumName,
		Duration:   time.Duration(item.Duration * float64(time.Second)),
		HasLyrics:  true,
	}, nil
}

func (p *LRCLIB) Detail(ctx context.Context, c Candidate) (*Detail, error) {
	endpoint := p.base + "/get/" + url.PathEscape(c.ReleaseID)
	var item lrclibItem
	if err := p.http.GetJSON(ctx, "lrclib", endpoint, nil, &item); err != nil {
		return nil, err
	}

	text := item.SyncedLyrics
	if text == "" {
		text = item.PlainLyrics
	}
	if strings.TrimSpace(text) == "" {
		return nil, Fail(KindNotFound, "lrclib", "这条记录没有可用歌词", nil)
	}

	return &Detail{
		Lyrics: text,
		Tags: model.TagFields{
			Title:  item.TrackName,
			Artist: item.ArtistName,
			Album:  item.AlbumName,
		},
	}, nil
}
