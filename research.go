package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	xhserrors "github.com/Zinghxy/xhs-research-mcp/errors"
	"github.com/Zinghxy/xhs-research-mcp/xiaohongshu"
)

type MultiSearchRequest struct {
	Keywords    []string                 `json:"keywords" binding:"required,min=1,max=8" jsonschema:"1 至 8 个非空搜索关键词"`
	Filters     xiaohongshu.FilterOption `json:"filters,omitempty" jsonschema:"搜索筛选条件，默认不限；双路召回时使用综合和最新排序"`
	DualRecall  bool                     `json:"dual_recall,omitempty" jsonschema:"同时使用综合和最新排序，默认 false"`
	MaxPerQuery int                      `json:"max_per_query,omitempty" jsonschema:"每路最多返回的条数，默认 20，上限 60"`
	Limit       int                      `json:"limit,omitempty" jsonschema:"聚合去重后的返回条数，默认 40，上限 960"`
	Compact     *bool                    `json:"compact,omitempty" jsonschema:"返回精简结构，默认 true；false 返回原始笔记字段"`
	NoCache     bool                     `json:"no_cache,omitempty" jsonschema:"跳过缓存读取并刷新，默认 false"`
}

type FeedTarget struct {
	FeedID    string `json:"feed_id" binding:"required" jsonschema:"搜索结果中的笔记 ID"`
	XsecToken string `json:"xsec_token" binding:"required" jsonschema:"搜索结果中的访问令牌 xsec_token"`
}

type BatchFeedDetailRequest struct {
	Items               []FeedTarget       `json:"items" binding:"required,min=1,max=20,dive" jsonschema:"1 至 20 篇笔记，每项提供 feed_id 和 xsec_token"`
	LoadAllComments     bool               `json:"load_all_comments,omitempty" jsonschema:"滚动加载更多评论，默认 false"`
	CommentConfig       *CommentLoadConfig `json:"comment_config,omitempty" jsonschema:"评论展开、数量与滚动速度配置"`
	FilterNoiseComments *bool              `json:"filter_noise_comments,omitempty" jsonschema:"精简模式过滤纯水评，默认 true"`
	DownloadImages      bool               `json:"download_images,omitempty" jsonschema:"下载笔记原图，默认 false"`
	ImageOutputDir      string             `json:"image_output_dir,omitempty" jsonschema:"输出目录，仅限 downloads/images 下；默认按笔记 ID 建目录"`
	Compact             *bool              `json:"compact,omitempty" jsonschema:"返回精简详情，默认 true；false 返回原始详情"`
	NoCache             bool               `json:"no_cache,omitempty" jsonschema:"跳过缓存读取并刷新，默认 false"`
}

type ResearchRequest struct {
	Keywords                []string                 `json:"keywords" binding:"required,min=1,max=6" jsonschema:"1 至 6 个非空搜索关键词"`
	Filters                 xiaohongshu.FilterOption `json:"filters,omitempty" jsonschema:"搜索筛选条件，默认不限；双路召回时使用综合和最新排序"`
	DualRecall              *bool                    `json:"dual_recall,omitempty" jsonschema:"同时使用综合和最新排序，默认 true"`
	MaxPerQuery             int                      `json:"max_per_query,omitempty" jsonschema:"每路最多返回的条数，默认 20，上限 60"`
	TopN                    int                      `json:"top_n,omitempty" jsonschema:"进入详情的笔记数量，默认 8，上限 15"`
	LoadAllComments         *bool                    `json:"load_all_comments,omitempty" jsonschema:"滚动加载更多评论，默认 true"`
	MaxCommentsPerNote      int                      `json:"max_comments_per_note,omitempty" jsonschema:"每篇目标一级评论数，默认 25，上限 500"`
	ClickMoreReplies        *bool                    `json:"click_more_replies,omitempty" jsonschema:"展开二级回复，默认 true"`
	DownloadShortDescImages bool                     `json:"download_short_desc_images,omitempty" jsonschema:"按需下载正文不足 120 字的图文笔记原图，默认 false"`
	Format                  string                   `json:"format,omitempty" jsonschema:"输出格式：json（默认）或 markdown"`
	NoCache                 bool                     `json:"no_cache,omitempty" jsonschema:"跳过缓存读取并刷新，默认 false"`
}

type rankedFeed struct {
	CompactFeed
	raw xiaohongshu.Feed
}

type rawRankedFeed struct {
	xiaohongshu.Feed
	MatchedKeywords []string `json:"matched_keywords,omitempty"`
	RecallSources   []string `json:"recall_sources,omitempty"`
	QualityFlags    []string `json:"quality_flags,omitempty"`
	Score           float64  `json:"score,omitempty"`
}

type MultiSearchResponse struct {
	Feeds    []any    `json:"feeds"`
	Count    int      `json:"count"`
	Warnings []string `json:"warnings,omitempty"`
}

type BatchDetailItem struct {
	FeedID      string   `json:"feed_id"`
	Detail      any      `json:"detail,omitempty"`
	LocalImages []string `json:"local_images,omitempty"`
	Error       string   `json:"error,omitempty"`
	ImageError  string   `json:"image_error,omitempty"`
}

type BatchDetailResponse struct {
	Items   []BatchDetailItem `json:"items"`
	Warning string            `json:"warning,omitempty"`
}

type ResearchResponse struct {
	BatchDetailResponse
	OtherCandidates []CompactFeed `json:"other_candidates"`
	Warnings        []string      `json:"warnings,omitempty"`
}

func enabled(option *bool) bool { return option == nil || *option }

func bounded(value, fallback, ceiling int) int {
	if value <= 0 {
		return fallback
	}
	return min(value, ceiling)
}

func detailConfig(req *CommentLoadConfig) xiaohongshu.CommentLoadConfig {
	if req == nil {
		return xiaohongshu.DefaultCommentLoadConfig()
	}
	return xiaohongshu.CommentLoadConfig(*req)
}

func blocked(err error) bool {
	return errors.Is(err, xhserrors.ErrVerificationRequired) || errors.Is(err, xhserrors.ErrLoginRequired)
}

func validKeywords(input []string, limit int) ([]string, error) {
	if len(input) < 1 || len(input) > limit {
		return nil, invalidResearchInput("关键词必须为 1 至 %d 个", limit)
	}
	result := make([]string, 0, len(input))
	for _, k := range input {
		k = strings.Join(strings.Fields(k), " ")
		if k == "" {
			return nil, invalidResearchInput("关键词不能为空")
		}
		if !slices.Contains(result, k) {
			result = append(result, k)
		}
	}
	return result, nil
}

func scoreFeed(f *CompactFeed) {
	title := strings.ToLower(f.Title)
	terms := make(map[string]bool)
	for _, k := range f.MatchedKeywords {
		for _, term := range strings.Fields(strings.ToLower(k)) {
			terms[term] = true
		}
	}
	f.Score = 2*float64(len(f.MatchedKeywords)) + math.Log1p(float64(f.Comments)) + 0.25*math.Log1p(float64(f.Likes))
	for term := range terms {
		if strings.Contains(title, term) {
			f.Score += 2
		}
	}
	if f.Collects > 0 {
		f.Score += min(2, 2*float64(f.Collects)/float64(max(f.Likes, 1)))
	}
	if title == "" {
		f.QualityFlags = append(f.QualityFlags, "empty_title")
		f.Score -= 0.5
	}
	if f.Comments >= 30 && f.Likes < 5 {
		f.QualityFlags = append(f.QualityFlags, "unusual_engagement")
		f.Score -= 0.5
	}
	for _, term := range []string{"私信领", "扣111", "资料免费送", "加微信", "进群领"} {
		if strings.Contains(strings.ReplaceAll(title, " ", ""), term) {
			f.QualityFlags = append(f.QualityFlags, "possible_promotion")
			f.Score -= 2
			break
		}
	}
}

func (s *XiaohongshuService) recall(ctx context.Context, req MultiSearchRequest) ([]rankedFeed, []string, error) {
	keywords, err := validKeywords(req.Keywords, 8)
	if err != nil {
		return nil, nil, err
	}
	if err := req.Filters.Validate(); err != nil {
		return nil, nil, invalidResearchInput("%s", err)
	}
	index := make(map[string]int)
	candidates := make([]rankedFeed, 0)
	var warnings []string
	var lastErr error
	succeeded := false
	orders := []string{preferred(req.Filters.SortBy, "综合")}
	if req.DualRecall {
		orders = []string{"综合", "最新"}
	}
queries:
	for _, keyword := range keywords {
		for _, order := range orders {
			filters := req.Filters
			filters.SortBy = order
			result, err := s.searchFeeds(ctx, keyword, bounded(req.MaxPerQuery, 20, 60), req.NoCache, filters)
			if err != nil {
				if ctx.Err() != nil {
					return nil, nil, ctx.Err()
				}
				lastErr = err
				warnings = append(warnings, fmt.Sprintf("%s / %s: %v", keyword, order, err))
				if blocked(err) {
					break queries
				}
				continue
			}
			succeeded = true
			for _, feed := range result.Feeds {
				i, ok := index[feed.ID]
				if !ok {
					i = len(candidates)
					index[feed.ID] = i
					candidates = append(candidates, rankedFeed{compactFeed(feed), feed})
				}
				target := &candidates[i]
				if target.XsecToken == "" && feed.XsecToken != "" {
					target.XsecToken = feed.XsecToken
					target.raw.XsecToken = feed.XsecToken
				}
				if !slices.Contains(target.MatchedKeywords, keyword) {
					target.MatchedKeywords = append(target.MatchedKeywords, keyword)
				}
				if !slices.Contains(target.RecallSources, order) {
					target.RecallSources = append(target.RecallSources, order)
				}
			}
		}
	}
	if !succeeded && lastErr != nil {
		return nil, nil, lastErr
	}
	for i := range candidates {
		scoreFeed(&candidates[i].CompactFeed)
	}
	slices.SortStableFunc(candidates, func(a, b rankedFeed) int {
		if a.Score > b.Score {
			return -1
		}
		if a.Score < b.Score {
			return 1
		}
		return 0
	})
	return candidates, warnings, nil
}

func selectFeeds(candidates []rankedFeed, limit int, dual bool) []rankedFeed {
	limit = min(limit, len(candidates))
	selected := append([]rankedFeed{}, candidates[:limit]...)
	if !dual {
		return selected
	}
	quota := (limit*3 + 9) / 10
	current := 0
	for _, f := range selected {
		if slices.Contains(f.RecallSources, "最新") {
			current++
		}
	}
	replace := limit - 1
	for _, f := range candidates[limit:] {
		if current >= quota {
			break
		}
		if !slices.Contains(f.RecallSources, "最新") {
			continue
		}
		for replace >= 0 && slices.Contains(selected[replace].RecallSources, "最新") {
			replace--
		}
		if replace < 0 {
			break
		}
		selected[replace] = f
		replace--
		current++
	}
	slices.SortStableFunc(selected, func(a, b rankedFeed) int {
		if a.Score > b.Score {
			return -1
		}
		if a.Score < b.Score {
			return 1
		}
		return 0
	})
	return selected
}

func (s *XiaohongshuService) multiSearch(ctx context.Context, req MultiSearchRequest) (MultiSearchResponse, error) {
	candidates, warnings, err := s.recall(ctx, req)
	if err != nil {
		return MultiSearchResponse{}, err
	}
	chosen := selectFeeds(candidates, bounded(req.Limit, 40, 960), req.DualRecall)
	result := MultiSearchResponse{Feeds: make([]any, 0, len(chosen)), Count: len(chosen), Warnings: warnings}
	for _, f := range chosen {
		if enabled(req.Compact) {
			result.Feeds = append(result.Feeds, f.CompactFeed)
		} else {
			result.Feeds = append(result.Feeds, rawRankedFeed{f.raw, f.MatchedKeywords, f.RecallSources, f.QualityFlags, f.Score})
		}
	}
	return result, nil
}

func (s *XiaohongshuService) batchDetail(ctx context.Context, req BatchFeedDetailRequest, shortOnly bool) (BatchDetailResponse, error) {
	result := BatchDetailResponse{Items: make([]BatchDetailItem, 0, len(req.Items))}
	if len(req.Items) < 1 || len(req.Items) > 20 {
		return result, invalidResearchInput("笔记数量必须为 1 至 20")
	}
	if req.DownloadImages {
		if err := validateImageDirectory(req.ImageOutputDir, req.Items[0].FeedID); err != nil {
			return result, err
		}
	}
	config := detailConfig(req.CommentConfig)
	err := s.browser.withLease(ctx, func(ctx context.Context) error {
		for _, target := range req.Items {
			if ctx.Err() != nil {
				result.Warning = ctx.Err().Error()
				break
			}
			item := BatchDetailItem{FeedID: target.FeedID}
			if target.FeedID == "" || target.XsecToken == "" {
				item.Error = "feed_id 和 xsec_token 必填"
				result.Items = append(result.Items, item)
				continue
			}
			detail, err := s.feedDetail(ctx, target.FeedID, target.XsecToken, req.LoadAllComments, config, req.NoCache)
			if err != nil {
				item.Error = err.Error()
				result.Items = append(result.Items, item)
				if blocked(err) {
					result.Warning = err.Error()
					break
				}
				continue
			}
			compact := compactDetail(detail, target.XsecToken, enabled(req.FilterNoiseComments))
			if req.DownloadImages && (!shortOnly || compact.ShortDescHint) && len(compact.Images) > 0 {
				downloaded, err := downloadImages(ctx, target.FeedID, compact.Images, len(compact.Images), req.ImageOutputDir)
				for _, image := range downloaded {
					compact.LocalImages = append(compact.LocalImages, image.LocalPath)
				}
				if err != nil {
					item.ImageError = err.Error()
				}
			}
			if enabled(req.Compact) {
				item.Detail = compact
			} else {
				item.Detail = detail
				item.LocalImages = compact.LocalImages
			}
			result.Items = append(result.Items, item)
		}
		return nil
	})
	return result, err
}

func (s *XiaohongshuService) research(ctx context.Context, req ResearchRequest) (any, error) {
	keywords, err := validKeywords(req.Keywords, 6)
	if err != nil {
		return nil, err
	}
	if req.Format != "" && req.Format != "json" && req.Format != "markdown" {
		return nil, invalidResearchInput("format 必须为 json 或 markdown")
	}
	dual := enabled(req.DualRecall)
	candidates, warnings, err := s.recall(ctx, MultiSearchRequest{Keywords: keywords, Filters: req.Filters, DualRecall: dual, MaxPerQuery: req.MaxPerQuery, NoCache: req.NoCache})
	if err != nil {
		return nil, err
	}
	result := ResearchResponse{
		BatchDetailResponse: BatchDetailResponse{Items: []BatchDetailItem{}},
		OtherCandidates:     []CompactFeed{}, Warnings: warnings,
	}
	if len(warnings) > 0 {
		last := warnings[len(warnings)-1]
		if strings.Contains(last, xhserrors.ErrVerificationRequired.Error()) || strings.Contains(last, xhserrors.ErrLoginRequired.Error()) {
			for _, f := range candidates {
				result.OtherCandidates = append(result.OtherCandidates, f.CompactFeed)
			}
			return formatResearch(result, req.Format), nil
		}
	}
	chosen := selectFeeds(candidates, bounded(req.TopN, 8, 15), dual)
	ids := make(map[string]bool, len(chosen))
	targets := make([]FeedTarget, 0, len(chosen))
	for _, f := range chosen {
		ids[f.ID] = true
		targets = append(targets, FeedTarget{f.ID, f.XsecToken})
	}
	for _, f := range candidates {
		if !ids[f.ID] {
			result.OtherCandidates = append(result.OtherCandidates, f.CompactFeed)
		}
	}
	if len(targets) > 0 {
		result.BatchDetailResponse, err = s.batchDetail(ctx, BatchFeedDetailRequest{
			Items: targets, LoadAllComments: enabled(req.LoadAllComments), DownloadImages: req.DownloadShortDescImages, NoCache: req.NoCache,
			CommentConfig: &CommentLoadConfig{MaxCommentItems: bounded(req.MaxCommentsPerNote, 25, 500), ClickMoreReplies: enabled(req.ClickMoreReplies), PrioritizeAuthorReplies: true},
		}, true)
		if err != nil {
			return nil, err
		}
	}
	return formatResearch(result, req.Format), nil
}

func formatResearch(result ResearchResponse, format string) any {
	if format != "markdown" {
		return result
	}
	var out strings.Builder
	for _, warning := range result.Warnings {
		if warning != "" {
			fmt.Fprintf(&out, "> %s\n\n", warning)
		}
	}
	if result.Warning != "" {
		fmt.Fprintf(&out, "> %s\n\n", result.Warning)
	}
	for _, item := range result.Items {
		fmt.Fprintf(&out, "## %s\n\n", item.FeedID)
		if detail, ok := item.Detail.(CompactFeedDetail); ok {
			fmt.Fprintf(&out, "### %s\n\n%s\n\n", detail.Title, detail.Desc)
			detail.Title, detail.Desc = "", ""
			metadata, _ := json.Marshal(detail)
			fmt.Fprintf(&out, "%s\n\n", metadata)
		}
		if item.ImageError != "" {
			fmt.Fprintf(&out, "> 图片下载：%s\n\n", item.ImageError)
		}
		if item.Error != "" {
			fmt.Fprintf(&out, "> %s\n\n", item.Error)
		}
	}
	if len(result.OtherCandidates) > 0 {
		out.WriteString("## 其他候选\n\n")
		for _, candidate := range result.OtherCandidates {
			entry, _ := json.Marshal(candidate)
			fmt.Fprintf(&out, "- %s\n", entry)
		}
	}
	return out.String()
}
