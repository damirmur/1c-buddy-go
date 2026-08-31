package openai

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
)

func randHex() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func errorBody(message, etype string, code int) map[string]any {
	return map[string]any{
		"error": map[string]any{
			"message": message,
			"type":    etype,
			"code":    code,
		},
	}
}

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONStatus(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
