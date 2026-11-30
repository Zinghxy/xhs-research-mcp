package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/h2non/filetype"
)

const maxImageBytes = 32 << 20

type DownloadFeedImagesRequest struct {
	FeedID    string   `json:"feed_id" binding:"required" jsonschema:"笔记 ID，1 至 80 个英文字母、数字、下划线或连字符"`
	XsecToken string   `json:"xsec_token,omitempty" jsonschema:"笔记访问令牌，省略 image_urls 时必填"`
	ImageURLs []string `json:"image_urls,omitempty" jsonschema:"小红书 CDN 原图链接列表，省略则从笔记详情获取"`
	MaxImages int      `json:"max_images,omitempty" jsonschema:"最多下载的图片数，默认 9，上限 80"`
	OutputDir string   `json:"output_dir,omitempty" jsonschema:"仅限 downloads/images 下，默认 downloads/images/<feed_id>"`
}

type DownloadedImage struct {
	LocalPath string `json:"local_path"`
	SizeBytes int64  `json:"size_bytes"`
	MIMEType  string `json:"mime_type"`
}

type DownloadFeedImagesResponse struct {
	Images  []DownloadedImage `json:"images"`
	Warning string            `json:"warning,omitempty"`
}

var safeFeedID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

func imageURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Port() != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("无效的图片链接")
	}
	host := strings.ToLower(u.Hostname())
	if host != "xhscdn.com" && !strings.HasSuffix(host, ".xhscdn.com") {
		return nil, fmt.Errorf("不支持的图片域名")
	}
	u.Scheme = "https"
	return u, nil
}

var imageClient = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 || req.URL.Scheme != "https" {
			return fmt.Errorf("禁止此图片重定向")
		}
		_, err := imageURL(req.URL.String())
		return err
	},
}

func (s *XiaohongshuService) downloadFeedImages(ctx context.Context, req DownloadFeedImagesRequest) (DownloadFeedImagesResponse, error) {
	if err := validateImageDirectory(req.OutputDir, req.FeedID); err != nil {
		return DownloadFeedImagesResponse{}, err
	}
	limit := bounded(req.MaxImages, 9, 80)
	images := req.ImageURLs
	for _, link := range images[:min(len(images), limit)] {
		if _, err := imageURL(link); err != nil {
			return DownloadFeedImagesResponse{}, invalidResearchInput("%s", err)
		}
	}
	if len(images) == 0 {
		if req.XsecToken == "" {
			return DownloadFeedImagesResponse{}, invalidResearchInput("请提供 image_urls 或 xsec_token")
		}
		detail, err := s.GetFeedDetail(ctx, req.FeedID, req.XsecToken, false)
		if err != nil {
			return DownloadFeedImagesResponse{}, err
		}
		images = compactDetail(detail, req.XsecToken, false).Images
	}
	downloaded, err := downloadImages(ctx, req.FeedID, images, limit, req.OutputDir)
	if err != nil && len(downloaded) == 0 {
		return DownloadFeedImagesResponse{}, err
	}
	result := DownloadFeedImagesResponse{Images: downloaded}
	if err != nil {
		result.Warning = err.Error()
	}
	return result, nil
}

func validateImageDirectory(output, feedID string) error {
	base, err := filepath.Abs(filepath.Join("downloads", "images"))
	if err != nil {
		return err
	}
	_, err = imageDirectory(base, output, feedID)
	return err
}

func imageDirectory(base, requested, feedID string) (string, error) {
	if !safeFeedID.MatchString(feedID) {
		return "", invalidResearchInput("无效的 feed_id")
	}
	if requested == "" {
		return feedID, nil
	}
	if filepath.IsAbs(requested) {
		relative, err := filepath.Rel(base, requested)
		if err != nil {
			return "", invalidResearchInput("图片目录必须位于 downloads/images 下")
		}
		requested = relative
	} else if relative, err := filepath.Abs(requested); err == nil {
		if inside, err := filepath.Rel(base, relative); err == nil && filepath.IsLocal(inside) {
			requested = inside
		}
	}
	if !filepath.IsLocal(requested) {
		return "", invalidResearchInput("图片目录必须位于 downloads/images 下")
	}
	return filepath.Clean(requested), nil
}

func downloadImages(ctx context.Context, feedID string, links []string, limit int, output string) ([]DownloadedImage, error) {
	result := make([]DownloadedImage, 0)
	if len(links) == 0 {
		return result, nil
	}
	baseDir := filepath.Join("downloads", "images")
	base, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	dir, err := imageDirectory(base, output, feedID)
	if err != nil {
		return nil, err
	}
	working, err := os.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	defer working.Close()
	if err := working.MkdirAll(baseDir, 0755); err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(base); err != nil || !strings.EqualFold(resolved, base) {
		return nil, fmt.Errorf("图片下载根目录不可为符号链接")
	}
	root, err := working.OpenRoot(baseDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err := root.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	var failed []error
	for i, link := range links[:min(len(links), limit)] {
		if ctx.Err() != nil {
			failed = append(failed, ctx.Err())
			break
		}
		image, err := saveImage(ctx, root, base, dir, link)
		if err != nil {
			failed = append(failed, fmt.Errorf("第 %d 张图片: %w", i+1, err))
			continue
		}
		result = append(result, image)
	}
	return result, errors.Join(failed...)
}

func saveImage(ctx context.Context, root *os.Root, base, dir, raw string) (DownloadedImage, error) {
	u, err := imageURL(raw)
	if err != nil {
		return DownloadedImage{}, err
	}
	hash := sha256.Sum256([]byte(u.String()))
	stem := fmt.Sprintf("%x", hash[:16])
	for _, ext := range []string{"webp", "jpg", "png", "gif", "avif"} {
		name := filepath.Join(dir, stem+"."+ext)
		if info, err := root.Lstat(name); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			mime := "image/" + ext
			if ext == "jpg" {
				mime = "image/jpeg"
			}
			return DownloadedImage{filepath.Join(base, name), info.Size(), mime}, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return DownloadedImage{}, fmt.Errorf("无效的图片请求")
	}
	req.Header.Set("Referer", "https://www.xiaohongshu.com/")
	req.Header.Set("User-Agent", "xiaohongshu-mcp")
	response, err := imageClient.Do(req)
	if err != nil {
		return DownloadedImage{}, fmt.Errorf("图片下载失败")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return DownloadedImage{}, fmt.Errorf("图片服务器返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxImageBytes+1))
	if err != nil {
		return DownloadedImage{}, err
	}
	if len(body) > maxImageBytes {
		return DownloadedImage{}, fmt.Errorf("图片超过 32 MiB")
	}
	kind, err := filetype.Match(body)
	if err != nil || kind.MIME.Type != "image" {
		return DownloadedImage{}, fmt.Errorf("无法识别图片格式")
	}
	name := filepath.Join(dir, stem+"."+kind.Extension)
	temp := fmt.Sprintf("%s.%x.part", name, rand.Uint64())
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return DownloadedImage{}, err
	}
	defer root.Remove(temp)
	_, writeErr := file.Write(body)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return DownloadedImage{}, err
	}
	if err := root.Rename(temp, name); err != nil {
		return DownloadedImage{}, err
	}
	return DownloadedImage{filepath.Join(base, name), int64(len(body)), kind.MIME.Value}, nil
}
