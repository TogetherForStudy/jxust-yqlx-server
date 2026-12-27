package services

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/server"
)

func TestRAGFlowMCPRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("MCP 请求被转发到了其他端口")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer other.Close()

	mcp := server.NewStreamableHTTPServer(server.NewMCPServer("test", "1.0"))
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp)
	mux.Handle("/same", http.RedirectHandler("/mcp", http.StatusTemporaryRedirect))
	mux.Handle("/other", http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	origin := httptest.NewServer(mux)
	defer origin.Close()

	service := NewChatService(nil, &config.Config{LLM: config.LLM{
		RAGFlowMCPURL: origin.URL + "/same",
		RAGFlowAPIKey: "test-token",
	}})
	client, err := service.initRAGFlowMCP(t.Context(), 1, 2)
	if err != nil {
		t.Fatalf("同源重定向后初始化失败: %v", err)
	}
	defer client.Close()

	service.cfg.RAGFlowMCPURL = origin.URL + "/other"
	_, err = service.initRAGFlowMCP(t.Context(), 1, 2)
	if !errors.Is(err, transport.ErrCrossOriginRedirect) {
		t.Fatalf("期望拒绝跨源重定向，实际返回 %v", err)
	}
}
