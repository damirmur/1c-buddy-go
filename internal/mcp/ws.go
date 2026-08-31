package mcp

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/websocket"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// RoutesWS registers the WebSocket transport for MCP (standard JSON-RPC over a
// single socket). Each text frame is one JSON-RPC message; responses are sent
// back as text frames on the same connection. Notifications receive no reply.
func (h *HTTPServer) RoutesWS(mux *http.ServeMux) {
	mux.HandleFunc("/mcp/ws", h.handleMCPWS)
}

func (h *HTTPServer) handleMCPWS(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	// Session is bound to the connection for the lifetime of the socket.
	var sessID string
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var payload map[string]any
		if err := json.Unmarshal(data, &payload); err != nil {
			_ = conn.WriteJSON(rpcError(nil, -32700, "Parse error"))
			continue
		}
		resp, newSession, isNotif := h.processMessage(payload, sessID)
		if newSession != "" {
			sessID = newSession
		}
		if isNotif {
			continue
		}
		if err := conn.WriteJSON(resp); err != nil {
			return
		}
	}
}
