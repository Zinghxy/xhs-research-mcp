package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type invalidResearchRequest struct{ error }

func invalidResearchInput(format string, args ...any) error {
	return invalidResearchRequest{fmt.Errorf(format, args...)}
}

func registerCountedTool[T any, R any](server *mcp.Server, count *int, tool *mcp.Tool, handler mcp.ToolHandlerFor[T, R]) {
	mcp.AddTool(server, tool, handler)
	(*count)++
}

func researchHTTP[T any, R any](fn func(context.Context, T) (R, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req T
		if err := c.ShouldBindJSON(&req); err != nil {
			respondError(c, http.StatusBadRequest, "INVALID_REQUEST", "请求参数错误", err.Error())
			return
		}
		result, err := fn(c.Request.Context(), req)
		if err != nil {
			var invalid invalidResearchRequest
			if errors.As(err, &invalid) {
				respondError(c, http.StatusBadRequest, "INVALID_REQUEST", "请求参数错误", err.Error())
			} else {
				respondError(c, http.StatusInternalServerError, "RESEARCH_FAILED", "请求未完成", err.Error())
			}
			return
		}
		respondSuccess(c, result, "请求完成")
	}
}

func registerResearchTool[T any, R any](server *mcp.Server, count *int, name, description string, fn func(context.Context, T) (R, error)) {
	registerCountedTool(server, count, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		withPanicRecovery(name, func(ctx context.Context, _ *mcp.CallToolRequest, req T) (*mcp.CallToolResult, any, error) {
			result, err := fn(ctx, req)
			if err != nil {
				return nil, nil, err
			}
			if markdown, ok := any(result).(string); ok {
				return convertToMCPResult(&MCPToolResult{Content: []MCPContent{{Type: "text", Text: markdown}}}), nil, nil
			}
			return convertToMCPResult(marshalMCPResult(result, name)), nil, nil
		}))
}

func (s *XiaohongshuService) batchDetails(ctx context.Context, req BatchFeedDetailRequest) (BatchDetailResponse, error) {
	return s.batchDetail(ctx, req, false)
}
