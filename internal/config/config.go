package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Settings mirrors the Python pydantic Settings (env-only).
type Settings struct {
	// Gateway auth (optional). If empty, OpenAI-compatible API is disabled.
	OpenAICompatAPIKey string

	// Upstream 1C.ai API
	OnecAIToken     string
	OnecAIBaseURL   string
	OnecAITimeout  int
	OnecAISkillName string

	// Model defaults
	OnecAIUILanguage         string
	OnecAIProgrammingLang   string
	OnecAIScriptLang        string
	DefaultSSLVersion       string
	Default1CConfiguration  string

	// Session management
	MaxActiveSessions int
	SessionTTL       int

	// MCP tools input limits
	MCPToolInputMinLength int
	MCPToolInputMaxLength int
	MCPToolCallMode       string

	// Global input length limit for upstream server
	OnecAIInputMaxLength int

	// Outgoing HTTP / TLS
	SSLVerify bool

	// Logging
	LogRequestBodyMaxLength int

	// Chat file attachments
	MaxAttachedFilesSizeKB int

	// Chat customization
	ChatCustomInstructionsEnabled bool
	ChatCustomMCPEnabled           bool
	ChatCustomInstructionsMaxLength int
	ChatCustomMCPMaxServers        int
	ChatCustomMCPMaxToolsPerServer int

	// Public model id
	PublicModelID string

	// HTTP server
	Host string
	Port int

	// TLS / proxy
	SSLVerifyEnv string
	HTTPSProxy   string
	NoProxy      string
	SSLCertFile  string
	SSLCertDir   string
}

// Load reads configuration from environment variables, applying the same
// defaults as the Python implementation. A local `.env` file (in the current
// working directory, the executable's directory, or its parent) is loaded first
// so values there are available as env vars. OS environment variables always
// take precedence over `.env`.
func Load() *Settings {
	loadDotEnv()
	s := &Settings{
		OpenAICompatAPIKey:              getenv("OPENAI_COMPAT_API_KEY", ""),
		OnecAIToken:                     getenv("ONEC_AI_TOKEN", ""),
		OnecAIBaseURL:                   getenv("ONEC_AI_BASE_URL", "https://code.1c.ai"),
		OnecAITimeout:                   getenvInt("ONEC_AI_TIMEOUT", 30),
		OnecAISkillName:                 getenv("ONEC_AI_SKILL_NAME", "custom"),
		OnecAIUILanguage:                getenv("ONEC_AI_UI_LANGUAGE", "russian"),
		OnecAIProgrammingLang:           getenv("ONEC_AI_PROGRAMMING_LANGUAGE", ""),
		OnecAIScriptLang:                getenv("ONEC_AI_SCRIPT_LANGUAGE", ""),
		DefaultSSLVersion:               getenv("DEFAULT_SSL_VERSION", ""),
		Default1CConfiguration:          getenv("DEFAULT_1C_CONFIGURATION", ""),
		MaxActiveSessions:               getenvInt("MAX_ACTIVE_SESSIONS", 300),
		SessionTTL:                      getenvInt("SESSION_TTL", 3600),
		MCPToolInputMinLength:           getenvInt("MCP_TOOL_INPUT_MIN_LENGTH", 4),
		MCPToolInputMaxLength:           getenvInt("MCP_TOOL_INPUT_MAX_LENGTH", 100000),
		MCPToolCallMode:                 getenv("MCP_TOOL_CALL_MODE", "direct"),
		OnecAIInputMaxLength:            getenvInt("ONEC_AI_INPUT_MAX_LENGTH", 100000),
		SSLVerify:                       getenvBool("SSL_VERIFY", true),
		LogRequestBodyMaxLength:         getenvInt("LOG_REQUEST_BODY_MAX_LENGTH", 40000),
		MaxAttachedFilesSizeKB:          getenvInt("MAX_ATTACHED_FILES_SIZE_KB", 100),
		ChatCustomInstructionsEnabled:   getenvBool("CHAT_CUSTOM_INSTRUCTIONS_ENABLED", false),
		ChatCustomMCPEnabled:            getenvBool("CHAT_CUSTOM_MCP_ENABLED", false),
		ChatCustomInstructionsMaxLength: getenvInt("CHAT_CUSTOM_INSTRUCTIONS_MAX_LENGTH", 4000),
		ChatCustomMCPMaxServers:         getenvInt("CHAT_CUSTOM_MCP_MAX_SERVERS", 10),
		ChatCustomMCPMaxToolsPerServer:  getenvInt("CHAT_CUSTOM_MCP_MAX_TOOLS_PER_SERVER", 100),
		PublicModelID:                   getenv("PUBLIC_MODEL_ID", "1c-buddy"),
		Host:                            getenv("HOST", "0.0.0.0"),
		Port:                            getenvInt("PORT", 6002),
		SSLVerifyEnv:                    getenv("SSL_VERIFY", ""),
		HTTPSProxy:                      getenv("HTTPS_PROXY", ""),
		NoProxy:                         getenv("NO_PROXY", ""),
		SSLCertFile:                  getenv("SSL_CERT_FILE", ""),
		SSLCertDir:                     getenv("SSL_CERT_DIR", ""),
	}
	return s
}

func getenv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// loadDotEnv loads the first `.env` file found in cwd, the executable's
// directory, or its parent. Values are applied only when the variable is not
// already present in the OS environment, so real env vars win.
func loadDotEnv() {
	dirs := []string{}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd)
	}
	if exe, err := os.Executable(); err == nil {
		ed := filepath.Dir(exe)
		dirs = append(dirs, ed)
		dirs = append(dirs, filepath.Dir(ed))
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, ".env")
		if _, err := os.Stat(p); err == nil {
			parseDotEnv(p)
			return
		}
	}
}

func parseDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = strings.Trim(val, `"'`)
		if _, ok := os.LookupEnv(key); !ok {
			_ = os.Setenv(key, val)
		}
	}
}

func getenvInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
