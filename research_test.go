package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/Zinghxy/xhs-research-mcp/xiaohongshu"
)

func TestParseCount(t *testing.T) {
	for input, want := range map[string]int{"1.2万": 12000, "1.35亿": 135000000, "1000+": 1000, "1,235": 1235, "2.4K": 2400, "-1": 0, "NaN": 0, "": 0} {
		require.Equal(t, want, parseCount(input), input)
	}
}

func TestCleanCommentsPreservesContext(t *testing.T) {
	comments := []xiaohongshu.Comment{
		{ID: "noise", Content: "蹲！[笑哭R]"},
		{ID: "popular", Content: "好", LikeCount: "30"},
		{ID: "parent", Content: "求", SubComments: []xiaohongshu.Comment{{ID: "followup", Content: "赞", UserInfo: xiaohongshu.User{UserID: "writer"}, IPLocation: "广东", CreateTime: 1750000000000}}},
		{ID: "author", Content: "", UserInfo: xiaohongshu.User{UserID: "writer"}},
		{ID: "short", Content: "有接送"},
	}
	filtered, count := cleanComments(comments, "writer", true)
	require.Equal(t, 1, count)
	require.Len(t, filtered, 4)
	require.Equal(t, "author", filtered[0].ID)
	require.Equal(t, "parent", filtered[1].ID)
	require.Equal(t, "广东", filtered[1].SubComments[0].IPLocation)
	require.True(t, filtered[1].SubComments[0].IsAuthor)
	raw, count := cleanComments(comments, "writer", false)
	require.Len(t, raw, 5)
	require.Zero(t, count)
	require.Equal(t, "noise", raw[0].ID)
}

func TestCompactPreservesBodyAndImages(t *testing.T) {
	body := strings.Repeat("正文", 150)
	raw := &FeedDetailResponse{FeedID: "1", Data: &xiaohongshu.FeedDetailResponse{
		Note: xiaohongshu.FeedDetail{Desc: body, User: xiaohongshu.User{NickName: "作者"},
			ImageList: []xiaohongshu.DetailImageInfo{{URLDefault: "image-1", URLPre: "duplicate"}, {URLPre: "image-2"}}},
		Comments: xiaohongshu.CommentList{HasMore: true},
	}}
	result := compactDetail(raw, "a+b=", true)
	require.Equal(t, body, result.Desc)
	require.Equal(t, []string{"image-1", "image-2"}, result.Images)
	require.Equal(t, "作者", result.Author)
	require.Contains(t, result.URL, "a%2Bb%3D")
	require.True(t, result.HasMoreComments)
	data, err := json.Marshal(result)
	require.NoError(t, err)
	require.NotContains(t, strings.ToLower(string(data)), "nickname")
}

func TestSelectFeedsKeepsLatestQuotaAndMarksPromotion(t *testing.T) {
	candidates := []rankedFeed{
		{CompactFeed: CompactFeed{ID: "a", Score: 5, RecallSources: []string{"综合"}}},
		{CompactFeed: CompactFeed{ID: "b", Score: 4}},
		{CompactFeed: CompactFeed{ID: "c", Score: 3}},
		{CompactFeed: CompactFeed{ID: "d", Score: 2, RecallSources: []string{"最新"}}},
	}
	selected := selectFeeds(candidates, 3, true)
	require.Equal(t, "d", selected[2].ID)
	post := CompactFeed{Title: "收藏攻略 私信领资料", MatchedKeywords: []string{"攻略"}}
	scoreFeed(&post)
	require.Contains(t, post.QualityFlags, "possible_promotion")
}

func TestResultCacheExpiresAndKeepsSnapshot(t *testing.T) {
	var cache ResultCache
	key := cacheKey("query", 20)
	item := []int{1}
	cache.put(key, item, time.Minute)
	item[0] = 2
	var value []int
	require.True(t, cache.get(key, &value))
	require.Equal(t, []int{1}, value)
	cache.put(key, item, -time.Second)
	require.False(t, cache.get(key, &value))
	cache.put(key, item, time.Minute)
	cache.clear()
	require.False(t, cache.get(key, &value))
}

func TestImageConstraints(t *testing.T) {
	base := t.TempDir()
	for _, value := range []string{"../oops", filepath.Join(base, "..", "oops")} {
		_, err := imageDirectory(base, value, "good")
		require.Error(t, err)
	}
	_, err := imageDirectory(base, "", "../bad")
	require.Error(t, err)
	dir, err := imageDirectory(base, filepath.Join(base, "my-note"), "good")
	require.NoError(t, err)
	require.Equal(t, "my-note", dir)
	for _, value := range []string{"http://127.0.0.1/pic", "https://xhscdn.com.bad.example/img", "https://user@xhscdn.com/img"} {
		_, err := imageURL(value)
		require.Error(t, err)
	}
	u, err := imageURL("http://sns.xhscdn.com/image")
	require.NoError(t, err)
	require.Equal(t, "https", u.Scheme)
}

func TestReadonlyRoutesAndMCP(t *testing.T) {
	router := setupRoutes(NewAppServer(NewXiaohongshuService(), "", true))
	for _, route := range router.Routes() {
		require.NotContains(t, []string{"/api/v1/publish", "/api/v1/login/cookies", "/api/v1/feeds/comment", "/api/v1/notifications/reply"}, route.Path)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	require.Equal(t, http.StatusOK, recorder.Code)
	var rpc struct {
		Result struct{ Tools []struct{ Name string } }
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &rpc))
	var actual []string
	for _, tool := range rpc.Result.Tools {
		actual = append(actual, tool.Name)
	}
	slices.Sort(actual)
	require.Equal(t, []string{
		"batch_get_feed_detail", "check_login_status", "download_feed_images", "get_feed_detail", "get_login_qrcode",
		"get_my_profile", "list_feeds", "research_topic", "search_feeds", "search_feeds_multi", "user_profile",
	}, actual)
}

func TestLegacySearchGETUsesCompactQueryOption(t *testing.T) {
	service := NewXiaohongshuService()
	feed := xiaohongshu.Feed{ID: "1", NoteCard: xiaohongshu.NoteCard{DisplayTitle: "note"}}
	service.cache.put(cacheKey("search", "hotel", 40, []xiaohongshu.FilterOption{{}}), FeedsListResponse{Feeds: []xiaohongshu.Feed{feed}, Count: 1}, time.Minute)
	app := setupRoutes(NewAppServer(service, ""))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/feeds/search?keyword=hotel&max_results=40&compact=true", nil)
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, req)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"title":"note"`)
	require.NotContains(t, recorder.Body.String(), "noteCard")
}

func TestBrowserLeaseSupportsCancellationAndReuse(t *testing.T) {
	manager := newBrowserManager()
	ctx := context.Background()
	held := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- manager.withLease(ctx, func(ctx context.Context) error {
			close(held)
			<-release
			return manager.withLease(ctx, func(context.Context) error { return nil })
		})
	}()
	<-held
	wait, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	err := manager.withLease(wait, func(context.Context) error { return nil })
	close(release)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NoError(t, <-done)
	require.NoError(t, manager.withLease(ctx, func(context.Context) error { return nil }))
}

func TestResearchHTTPErrors(t *testing.T) {
	app := setupRoutes(NewAppServer(NewXiaohongshuService(), ""))
	validation := []struct{ path, body string }{
		{"/api/v1/feeds/search/multi", `{"keywords":["  "]}`},
		{"/api/v1/feeds/search/multi", `{"keywords":["hotel"],"filters":{"sort_by":"unknown"}}`},
		{"/api/v1/research", `{"keywords":["hotel"],"format":"text"}`},
		{"/api/v1/feeds/images/download", `{"feed_id":"note","image_urls":["https://example.com/image"]}`},
	}
	for _, tc := range validation {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		app.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusBadRequest, recorder.Code, tc.path)
		require.Contains(t, recorder.Body.String(), "INVALID_REQUEST")
	}
	app.POST("/runtime-failure", researchHTTP(func(context.Context, struct{}) (any, error) {
		return nil, errors.New("browser unavailable")
	}))
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/runtime-failure", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(recorder, req)
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	require.Contains(t, recorder.Body.String(), "RESEARCH_FAILED")
}
