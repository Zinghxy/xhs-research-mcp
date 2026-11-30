package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Zinghxy/xhs-research-mcp/xiaohongshu"
)

var reactionTag = regexp.MustCompile(`\[[^\[\]\r\n]{1,24}R\]`)

func commentText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, reactionTag.ReplaceAllString(s, ""))
}

func isNoise(s string) bool {
	switch commentText(s) {
	case "", "求", "求求", "蹲", "蹲蹲", "蹲后续", "踢", "踢踢", "顶", "dd", "cy", "插眼", "码", "码住", "mark", "1", "11", "111", "666", "接", "接好运", "好", "赞", "收藏了":
		return true
	}
	return false
}

func cleanComments(input []xiaohongshu.Comment, authorID string, filter bool) ([]CompactComment, int) {
	result := make([]CompactComment, 0, len(input))
	removed := 0
	for _, c := range input {
		children, count := cleanComments(c.SubComments, authorID, filter)
		removed += count
		author := authorID != "" && c.UserInfo.UserID == authorID
		author = author || slices.Contains(c.ShowTags, "is_author") || slices.Contains(c.ShowTags, "作者")
		likes := parseCount(c.LikeCount)
		if filter && !author && likes < 10 && len(children) == 0 && parseCount(c.SubCommentCount) == 0 && isNoise(c.Content) {
			removed++
			continue
		}
		result = append(result, CompactComment{
			ID: c.ID, Author: preferred(c.UserInfo.Nickname, c.UserInfo.NickName), AuthorID: c.UserInfo.UserID, IsAuthor: author,
			Content: c.Content, Likes: likes, Time: formatTime(c.CreateTime), IPLocation: c.IPLocation,
			Tags: c.ShowTags, SubCount: parseCount(c.SubCommentCount), SubComments: children,
		})
	}
	if filter {
		slices.SortStableFunc(result, func(a, b CompactComment) int {
			return commentRank(b) - commentRank(a)
		})
	}
	return result, removed
}

func commentRank(c CompactComment) int {
	if c.IsAuthor {
		return 100000
	}
	score := min(c.Likes, 1000) + min(utf8.RuneCountInString(commentText(c.Content)), 500)
	for _, child := range c.SubComments {
		if commentRank(child) >= 10000 {
			return score + 10000
		}
	}
	return score
}
