package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/roctup/1c-buddy/internal/chat"
	"github.com/roctup/1c-buddy/internal/config"
	"github.com/roctup/1c-buddy/internal/mcp"
	"github.com/roctup/1c-buddy/internal/onec"
	"github.com/roctup/1c-buddy/internal/openai"
)

const version = "1.4.1"

func main() {
	// Manual arg parsing so flags may appear before or after the mode,
	// matching the Python CLI: `1c-buddy http --port 6002`.
	args := os.Args[1:]
	mode := "http"
	host := ""
	port := 0
	logLevel := "INFO"
	reload := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "http" || a == "mcp-stdio" || a == "stdio":
			mode = a
		case a == "--host" || a == "-host":
			if i+1 < len(args) {
				i++
				host = args[i]
			}
		case a == "--port" || a == "-port":
			if i+1 < len(args) {
				i++
				port, _ = strconv.Atoi(args[i])
			}
		case a == "--log-level":
			if i+1 < len(args) {
				i++
				logLevel = args[i]
			}
		case a == "--reload":
			reload = true
		}
	}

	_ = reload
	_ = logLevel

	s := config.Load()
	if host != "" {
		s.Host = host
	}
	if port != 0 {
		s.Port = port
	}

	switch mode {
	case "mcp-stdio", "stdio":
		if err := mcp.RunStdio(s); err != nil {
			log.Fatalf("MCP stdio error: %v", err)
		}
		return
	case "http":
		runHTTP(s)
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q (expected 'http' or 'mcp-stdio')\n", mode)
		os.Exit(2)
	}
}

func runHTTP(s *config.Settings) {
	client := onec.NewClient(s)

	mux := http.NewServeMux()

	// Chat UI (WebSocket-based streaming).
	chatServer := chat.NewChatServer(s, client, version)
	staticFS := http.Dir("static")
	chatServer.Routes(mux, staticFS)

	// OpenAI-compatible API (mounted only if a key is configured).
	if s.OpenAICompatAPIKey != "" {
		oa := openai.NewServer(s, client)
		oa.Routes(mux)
		oa.RoutesWS(mux)
		log.Printf("OpenAI-compatible API enabled (HTTP + WebSocket)")
	} else {
		log.Printf("OpenAI-compatible API disabled (OPENAI_COMPAT_API_KEY not set)")
	}

	// MCP Streamable HTTP endpoint and WebSocket transport.
	mcpSrv := mcp.NewHTTPServer(mcp.NewMcpUpstreamClient(s))
	mcpSrv.Routes(mux)
	mcpSrv.RoutesWS(mux)

	// Root redirect to chat.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/chat", http.StatusTemporaryRedirect)
			return
		}
		http.NotFound(w, r)
	})

	addr := fmt.Sprintf("%s:%d", s.Host, s.Port)
	log.Printf("Starting 1C Buddy v%s - Gateway for code.1c.ai on %s", version, addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
