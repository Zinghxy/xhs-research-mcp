package main

import (
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Zinghxy/xhs-research-mcp/xiaohongshu"
)

type CompactFeed struct {
	ID              string   `json:"id"`
	XsecToken       string   `json:"xsec_token"`
	Title           string   `json:"title"`
	Type            string   `json:"type"`
	Author          string   `json:"author"`
	AuthorID        string   `json:"author_id,omitempty"`
	Likes           int      `json:"likes"`
	Collects        int      `json:"collects"`
	Comments        int      `json:"comments"`
	Shares          int      `json:"shares,omitempty"`
	CoverURL        string   `json:"cover_url,omitempty"`
	VideoDuration   int      `json:"video_duration,omitempty"`
	MatchedKeywords []string `json:"matched_keywords,omitempty"`
	RecallSources   []string `json:"recall_sources,omitempty"`
	QualityFlags    []string `json:"quality_flags,omitempty"`
	Score           float64  `json:"score,omitempty"`
}

type CompactFeedDetail struct {
	ID                 string                   `json:"id"`
	XsecToken          string                   `json:"xsec_token"`
	URL                string                   `json:"url"`
	Title              string                   `json:"title"`
	Desc               string                   `json:"desc"`
	Type               string                   `json:"type"`
	PublishTime        string                   `json:"publish_time,omitempty"`
	IPLocation         string                   `json:"ip_location,omitempty"`
	Author             string                   `json:"author"`
	AuthorID           string                   `json:"author_id,omitempty"`
	Likes              int                      `json:"likes"`
	Collects           int                      `json:"collects"`
	CommentsCount      int                      `json:"comments_count"`
	Shares             int                      `json:"shares,omitempty"`
	ImageCount         int                      `json:"image_count"`
	Images             []string                 `json:"images,omitempty"`
	LocalImages        []string                 `json:"local_images,omitempty"`
	ShortDescHint      bool                     `json:"short_desc_hint,omitempty"`
	VideoDuration      int                      `json:"video_duration,omitempty"`
	Video              *xiaohongshu.VideoDetail `json:"video,omitempty"`
	Comments           []CompactComment         `json:"comments"`
	FilteredNoiseCount int                      `json:"filtered_noise_count,omitempty"`
	HasMoreComments    bool                     `json:"has_more_comments,omitempty"`
}

type CompactComment struct {
	ID          string           `json:"id"`
	Author      string           `json:"author"`
	AuthorID    string           `json:"author_id,omitempty"`
	IsAuthor    bool             `json:"is_author,omitempty"`
	Content     string           `json:"content"`
	Likes       int              `json:"likes"`
	Time        string           `json:"time,omitempty"`
	IPLocation  string           `json:"ip_location,omitempty"`
	Tags        []string         `json:"tags,omitempty"`
	SubCount    int              `json:"sub_count,omitempty"`
	SubComments []CompactComment `json:"sub_comments,omitempty"`
}

func parseCount(value string) int {
	value = strings.NewReplacer(",", "", "，", "", "＋", "+").Replace(strings.TrimSpace(value))
	value = strings.TrimSpace(strings.TrimSuffix(value, "+"))
	scale := 1.0
	for _, unit := range []struct {
		suffix string
		factor float64
	}{{"万", 10000}, {"亿", 100000000}, {"千", 1000}, {"w", 10000}, {"k", 1000}} {
		if strings.HasSuffix(strings.ToLower(value), unit.suffix) {
			value = strings.TrimSpace(value[:len(value)-len(unit.suffix)])
			scale = unit.factor
			break
		}
	}
	n, err := strconv.ParseFloat(value, 64)
	n = math.Round(n * scale)
	if err != nil || math.IsNaN(n) || n <= 0 {
		return 0
	}
	if n >= float64(math.MaxInt) {
		return math.MaxInt
	}
	return int(n)
}

func preferred(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func compactFeed(feed xiaohongshu.Feed) CompactFeed {
	n := feed.NoteCard
	c := CompactFeed{
		ID: feed.ID, XsecToken: feed.XsecToken, Title: n.DisplayTitle, Type: n.Type,
		Author: preferred(n.User.Nickname, n.User.NickName), AuthorID: n.User.UserID,
		Likes: parseCount(n.InteractInfo.LikedCount), Collects: parseCount(n.InteractInfo.CollectedCount),
		Comments: parseCount(n.InteractInfo.CommentCount), Shares: parseCount(n.InteractInfo.SharedCount),
		CoverURL: preferred(n.Cover.URLDefault, n.Cover.URL, n.Cover.URLPre),
	}
	if c.CoverURL == "" {
		for _, item := range n.Cover.InfoList {
			if item.URL != "" {
				c.CoverURL = item.URL
				break
			}
		}
	}
	if n.Video != nil {
		c.VideoDuration = n.Video.Capa.Duration
	}
	return c
}

func compactSearch(result *FeedsListResponse) any {
	feeds := make([]CompactFeed, 0, len(result.Feeds))
	for _, feed := range result.Feeds {
		feeds = append(feeds, compactFeed(feed))
	}
	return struct {
		Feeds []CompactFeed `json:"feeds"`
		Count int           `json:"count"`
	}{feeds, len(feeds)}
}

func formatTime(t int64) string {
	if t <= 0 {
		return ""
	}
	if t < 100000000000 {
		return time.Unix(t, 0).UTC().Format(time.RFC3339)
	}
	return time.UnixMilli(t).UTC().Format(time.RFC3339)
}

func compactDetail(response *FeedDetailResponse, token string, filter bool) CompactFeedDetail {
	data := response.Data.(*xiaohongshu.FeedDetailResponse)
	n := data.Note
	token = preferred(n.XsecToken, token)
	link := url.URL{Scheme: "https", Host: "www.xiaohongshu.com", Path: "/explore/" + response.FeedID}
	if token != "" {
		link.RawQuery = url.Values{"xsec_token": {token}, "xsec_source": {"pc_search"}}.Encode()
	}
	result := CompactFeedDetail{
		ID: response.FeedID, XsecToken: token, URL: link.String(), Title: n.Title, Desc: n.Desc, Type: n.Type,
		PublishTime: formatTime(n.Time), IPLocation: n.IPLocation, Author: preferred(n.User.Nickname, n.User.NickName), AuthorID: n.User.UserID,
		Likes: parseCount(n.InteractInfo.LikedCount), Collects: parseCount(n.InteractInfo.CollectedCount),
		CommentsCount: parseCount(n.InteractInfo.CommentCount), Shares: parseCount(n.InteractInfo.SharedCount),
		ImageCount: len(n.ImageList), Video: n.Video, HasMoreComments: data.Comments.HasMore,
	}
	for _, image := range n.ImageList {
		if link := preferred(image.URLDefault, image.URLPre); link != "" {
			result.Images = append(result.Images, link)
		}
	}
	result.ShortDescHint = result.ImageCount > 0 && utf8.RuneCountInString(strings.TrimSpace(n.Desc)) < 120
	if n.Video != nil {
		result.VideoDuration = n.Video.Capa.Duration
	}
	result.Comments, result.FilteredNoiseCount = cleanComments(data.Comments.List, n.User.UserID, filter)
	return result
}
