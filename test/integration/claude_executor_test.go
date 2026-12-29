package integration

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	goodToken  = "fixture-good-token"
	staleToken = "fixture-stale-token"
)

type fakeExecutor struct {
	mu       sync.Mutex
	requests []string
	tokens   map[string]bool
	override func(w http.ResponseWriter, r *http.Request, method string) bool
}

func (server *fakeExecutor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var message struct {
		ID     any    `json:"id"`
		Method string `json:"method"`
	}
	body, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(body, &message)
	method := message.Method
	if r.Method != http.MethodPost {
		method = r.Method
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	server.mu.Lock()
	server.requests = append(server.requests, method)
	server.tokens[token] = true
	server.mu.Unlock()
	if r.URL.Path != "/mcp" || !strings.HasPrefix(r.Host, "localhost:") {
		http.Error(w, "wrong endpoint", http.StatusNotFound)
		return
	}
	if token != goodToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if server.override != nil && server.override(w, r, method) {
		return
	}
	if method != "initialize" && r.Header.Get("Mcp-Session-Id") != "fixture-session" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch method {
	case "initialize":
		w.Header().Set("Mcp-Session-Id", "fixture-session")
		writeResult(w, message.ID, `{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture","version":"1","title":"Fixture"},"capabilities":{"tools":{"listChanged":true},"logging":{}},"instructions":"Fixture instructions"}`)
	case "notifications/initialized":
		w.WriteHeader(http.StatusAccepted)
	case "tools/list":
		writeResult(w, message.ID, `{"tools":[{"name":"execute","description":"Run code","inputSchema":{"type":"object","properties":{"code":{"type":"string"}},"required":["code"]}},{"name":"skills","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}],"_meta":{}}`)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (server *fakeExecutor) log() string {
	server.mu.Lock()
	defer server.mu.Unlock()
	return strings.Join(server.requests, " ")
}

func (server *fakeExecutor) received(token string) bool {
	server.mu.Lock()
	defer server.mu.Unlock()
	return server.tokens[token]
}

func writeResult(w http.ResponseWriter, id any, result string) {
	w.Header().Set("Content-Type", "application/json")
	encoded, _ := json.Marshal(id)
	fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, encoded, result)
}

type hookFixture struct {
	home, store, script string
	env                 []string
	server              *fakeExecutor
	http                *httptest.Server
}

func newHookFixture(t *testing.T, keychain bool) *hookFixture {
	t.Helper()
	fixture := &hookFixture{home: t.TempDir(), server: &fakeExecutor{tokens: map[string]bool{}}}
	fixture.http = httptest.NewServer(fixture.server)
	t.Cleanup(fixture.http.Close)
	address, err := url.Parse(fixture.http.URL)
	if err != nil {
		t.Fatal(err)
	}
	port := address.Port()
	source, err := os.ReadFile(filepath.Join("..", "..", "files", "home", ".agents", "skills", "executor", "scripts", "check-executor"))
	if err != nil {
		t.Fatal(err)
	}
	platform := "no-keychain"
	fixture.store = filepath.Join(fixture.home, ".claude", ".credentials.json")
	security := filepath.Join(fixture.home, "security")
	if keychain {
		platform = runtime.GOOS
		fixture.store = filepath.Join(fixture.home, "keychain")
		writePolicyFixture(t, security, "#!/bin/bash\nprintf '%s\\n' \"$@\" >\"$HOME/security-args\"\n[[ -e $HOME/keychain ]] || exit 44\ncat \"$HOME/keychain\"\n")
	}
	script := string(source)
	for old, replacement := range map[string]string{"4400": port, "/usr/bin/security": security, `"darwin"`: `"` + platform + `"`} {
		if !strings.Contains(script, old) {
			t.Fatalf("hook no longer contains %q", old)
		}
		script = strings.ReplaceAll(script, old, replacement)
	}
	fixture.script = filepath.Join(fixture.home, "check-executor")
	writePolicyFixture(t, fixture.script, script)
	fixture.env = []string{"HOME=" + fixture.home, "USER=fixture-user", "PATH=/usr/bin:/bin"}
	fixture.configure(t, "http://localhost:"+port+"/mcp")
	fixture.login(t, goodToken, true)
	return fixture
}

func (fixture *hookFixture) serverURL() string {
	return strings.Replace(fixture.http.URL, "127.0.0.1", "localhost", 1) + "/mcp"
}

func (fixture *hookFixture) configure(t *testing.T, serverURL string) {
	t.Helper()
	writePolicyFixture(t, filepath.Join(fixture.home, ".claude.json"),
		fmt.Sprintf(`{"mcpServers":{"executor":{"type":"http","url":%q}}}`, serverURL))
}

func (fixture *hookFixture) login(t *testing.T, token string, refreshable bool) {
	t.Helper()
	entry := map[string]any{"serverName": "executor", "serverUrl": fixture.serverURL(), "accessToken": token, "expiresAt": 1}
	if refreshable {
		entry["refreshToken"] = "fixture-refresh-token"
	}
	contents, err := json.Marshal(map[string]any{"mcpOAuth": map[string]any{
		"other|1":    map[string]any{"serverName": "other", "serverUrl": "https://example.com/mcp", "accessToken": "fixture-other-token"},
		"executor|0": map[string]any{"serverName": "executor", "serverUrl": "https://example.com/mcp", "accessToken": "fixture-other-token", "expiresAt": 9},
		"executor|1": entry,
	}})
	if err != nil {
		t.Fatal(err)
	}
	writePolicyFixture(t, fixture.store+".new", string(contents))
	if err := os.Rename(fixture.store+".new", fixture.store); err != nil {
		t.Fatal(err)
	}
}

func (fixture *hookFixture) run(t *testing.T) (blockReason string, elapsed time.Duration) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), fixture.script)
	cmd.Env = fixture.env
	cmd.Stdin = strings.NewReader(`{"hook_event_name":"UserPromptSubmit","prompt":"hello"}`)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	err := cmd.Run()
	elapsed = time.Since(start)
	if err != nil || stderr.String() != "" {
		t.Fatalf("hook must exit 0 with no stderr: %v\n%s", err, stderr.String())
	}
	if strings.Contains(stdout.String(), "fixture-") {
		t.Fatalf("hook output contains a credential: %s", stdout.String())
	}
	if elapsed >= 5*time.Second {
		t.Fatalf("hook took %s, which exceeds its 5-second timeout", elapsed)
	}
	for _, token := range []string{"fixture-other-token", "fixture-refresh-token"} {
		if fixture.server.received(token) {
			t.Fatalf("hook sent %q to Executor", token)
		}
	}
	if stdout.String() == "" {
		return "", elapsed
	}
	var decision struct{ Decision, Reason string }
	if err := json.Unmarshal([]byte(stdout.String()), &decision); err != nil || decision.Decision != "block" || decision.Reason == "" {
		t.Fatalf("hook printed something other than a block decision: %v\n%s", err, stdout.String())
	}
	return decision.Reason, elapsed
}

func TestExecutorHookAllowsWorkingLogin(t *testing.T) {
	for _, keychain := range []bool{true, false} {
		t.Run(fmt.Sprintf("keychain=%t", keychain), func(t *testing.T) {
			fixture := newHookFixture(t, keychain)
			fixture.env = append(fixture.env, "http_proxy=http://127.0.0.1:1", "HTTP_PROXY=http://127.0.0.1:1")
			for range 2 {
				if reason, _ := fixture.run(t); reason != "" {
					t.Fatalf("hook blocked a working login: %s", reason)
				}
			}
			once := "initialize notifications/initialized tools/list"
			if got := fixture.server.log(); got != once+" "+once {
				t.Fatalf("each run must check the tools; requests = %s", got)
			}
			if keychain {
				if got, want := readPolicyLog(t, filepath.Join(fixture.home, "security-args")), "find-generic-password\n-a\nfixture-user\n-s\nClaude Code-credentials\n-w\n"; got != want {
					t.Fatalf("security arguments = %q, want %q", got, want)
				}
			}
		})
	}
}

func TestExecutorHookUsesCustomConfigDir(t *testing.T) {
	fixture := newHookFixture(t, true)
	dir := filepath.Join(fixture.home, "custom")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(fixture.home, ".claude.json"), filepath.Join(dir, ".claude.json")); err != nil {
		t.Fatal(err)
	}
	fixture.env = append(fixture.env, "CLAUDE_CONFIG_DIR="+dir)
	if reason, _ := fixture.run(t); reason != "" {
		t.Fatalf("hook blocked a working login: %s", reason)
	}
	want := fmt.Sprintf("Claude Code-credentials-%x\n", sha256.Sum256([]byte(dir)))[:len("Claude Code-credentials-")+8]
	if got := readPolicyLog(t, filepath.Join(fixture.home, "security-args")); !strings.Contains(got, want+"\n") {
		t.Fatalf("security arguments %q lack service %q", got, want)
	}
}

func TestExecutorHookRejectsMalformedReplies(t *testing.T) {
	for _, test := range []struct{ name, method, reply string }{
		{"bad capabilities", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"capabilities":"tools"}}`},
		{"boolean ID", "initialize", `{"jsonrpc":"2.0","id":true,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture","version":"1"},"capabilities":{"tools":{}}}}`},
		{"null tool schema", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills","inputSchema":null}]}}`},
		{"malformed tool after skills", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills","inputSchema":{"type":"object"}},null]}}`},
		{"array reply", "initialize", `[]`},
		{"array result", "initialize", `{"jsonrpc":"2.0","id":1,"result":[]}`},
		{"wrong JSON-RPC version", "initialize", `{"jsonrpc":"1.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture","version":"1"},"capabilities":{"tools":{}}}}`},
		{"string ID", "initialize", `{"jsonrpc":"2.0","id":"1","result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture","version":"1"},"capabilities":{"tools":{}}}}`},
		{"float ID", "initialize", `{"jsonrpc":"2.0","id":1.0,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture","version":"1"},"capabilities":{"tools":{}}}}`},
		{"missing protocol", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"serverInfo":{"name":"fixture","version":"1"},"capabilities":{"tools":{}}}}`},
		{"unsupported protocol", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","serverInfo":{"name":"fixture","version":"1"},"capabilities":{"tools":{}}}}`},
		{"missing server info", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}}}}`},
		{"null server info", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":null,"capabilities":{"tools":{}}}}`},
		{"non-string server name", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":1,"version":"1"},"capabilities":{"tools":{}}}}`},
		{"missing server version", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture"},"capabilities":{"tools":{}}}}`},
		{"string capabilities with valid server", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture","version":"1"},"capabilities":"tools"}}`},
		{"null tools capability", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture","version":"1"},"capabilities":{"tools":null}}}`},
		{"array tools capability", "initialize", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture","version":"1"},"capabilities":{"tools":[]}}}`},
		{"tools object", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":{}}}`},
		{"missing tool schema", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills"}]}}`},
		{"array tool schema", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills","inputSchema":[]}]}}`},
		{"non-object schema type", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills","inputSchema":{"type":"array"}}]}}`},
		{"missing schema type", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills","inputSchema":{}}]}}`},
		{"non-string name after skills", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills","inputSchema":{"type":"object"}},{"name":null,"inputSchema":{"type":"object"}}]}}`},
		{"empty name after skills", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills","inputSchema":{"type":"object"}},{"name":"","inputSchema":{"type":"object"}}]}}`},
		{"bad schema after skills", "tools/list", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"skills","inputSchema":{"type":"object"}},{"name":"execute","inputSchema":null}]}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newHookFixture(t, true)
			fixture.server.override = func(w http.ResponseWriter, _ *http.Request, method string) bool {
				if method != test.method {
					return false
				}
				if method == "initialize" {
					w.Header().Set("Mcp-Session-Id", "fixture-session")
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, test.reply)
				return true
			}
			if reason, _ := fixture.run(t); !strings.Contains(reason, "Check the executor entry") {
				t.Fatalf("hook must block malformed reply; reason = %q, requests = %s", reason, fixture.server.log())
			}
		})
	}
}

func TestExecutorHookWaitsForClaudeToRefresh(t *testing.T) {
	fixture := newHookFixture(t, true)
	fixture.login(t, staleToken, true)
	timer := time.AfterFunc(time.Second, func() { fixture.login(t, goodToken, true) })
	defer timer.Stop()
	if reason, elapsed := fixture.run(t); reason != "" || elapsed < time.Second {
		t.Fatalf("hook should allow the refreshed login after 1s; took %s: %s", elapsed, reason)
	}
	if got := strings.Count(fixture.server.log(), "initialize "); got != 2 {
		t.Fatalf("hook should send each token once; requests = %s", fixture.server.log())
	}
}

func TestExecutorHookBlocks(t *testing.T) {
	const signIn, start, invalid = "authenticate", "executor:run", "Check the executor entry"
	respond := func(on string, handler http.HandlerFunc) func(*testing.T, *hookFixture) {
		return func(_ *testing.T, fixture *hookFixture) {
			fixture.server.override = func(w http.ResponseWriter, r *http.Request, method string) bool {
				if method == on {
					handler(w, r)
				}
				return method == on
			}
		}
	}
	body := func(text string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, text) }
	}
	trickleBytes := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		for range 60 {
			if _, err := fmt.Fprint(w, " "); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	for _, test := range []struct {
		name, want string
		setup      func(*testing.T, *hookFixture)
	}{
		{"missing keychain item", signIn, func(t *testing.T, f *hookFixture) {
			if err := os.Remove(f.store); err != nil {
				t.Fatal(err)
			}
		}},
		{"signed out", signIn, func(t *testing.T, f *hookFixture) { f.login(t, "", true) }},
		{"rejected login", signIn, func(t *testing.T, f *hookFixture) { f.login(t, staleToken, false) }},
		{"rejected login without a refresh in time", signIn, func(t *testing.T, f *hookFixture) { f.login(t, staleToken, true) }},
		{"stalled keychain", "keychain did not answer", func(t *testing.T, f *hookFixture) {
			writePolicyFixture(t, filepath.Join(f.home, "security"), "#!/bin/bash\nexec sleep 10\n")
		}},
		{"malformed store", invalid, func(t *testing.T, f *hookFixture) { writePolicyFixture(t, f.store, "fixture-not-json") }},
		{"token that http.client refuses", invalid, func(t *testing.T, f *hookFixture) { f.login(t, goodToken+"\nX: y", false) }},
		{"wrong configured URL", invalid, func(t *testing.T, f *hookFixture) { f.configure(t, "http://localhost:1/mcp") }},
		{"missing server configuration", invalid, func(t *testing.T, f *hookFixture) { writePolicyFixture(t, filepath.Join(f.home, ".claude.json"), "{}") }},
		{"server down", start, func(_ *testing.T, f *hookFixture) { f.http.Close() }},
		{"server error", start, respond("tools/list", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })},
		{"slow response", start, respond("tools/list", trickleBytes)},
		{"invalid handshake", invalid, respond("initialize", body(`{"jsonrpc":"2.0","id":1,"result":{}}`))},
		{"malformed response", invalid, respond("tools/list", body("<html>"))},
		{"empty response", invalid, respond("tools/list", body("{}"))},
		{"JSON-RPC error", invalid, respond("tools/list", body(`{"jsonrpc":"2.0","id":2,"error":{"code":-1,"message":"fixture-error"}}`))},
		{"wrong request ID", invalid, respond("tools/list", body(`{"jsonrpc":"2.0","id":7,"result":{"tools":[{"name":"skills","inputSchema":{"type":"object"}}]}}`))},
		{"missing tool", invalid, respond("tools/list", body(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"other","inputSchema":{"type":"object"}}]}}`))},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			fixture := newHookFixture(t, true)
			test.setup(t, fixture)
			if reason, _ := fixture.run(t); !strings.Contains(reason, test.want) {
				t.Fatalf("hook reason %q lacks %q", reason, test.want)
			}
		})
	}
}

func TestExecutorHookDoesNotFollowRedirects(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	reached := make(chan struct{}, 1)
	other := &http.Server{Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached <- struct{}{} })}
	go func() { _ = other.Serve(listener) }()
	defer other.Close()
	fixture := newHookFixture(t, true)
	fixture.server.override = func(w http.ResponseWriter, _ *http.Request, _ string) bool {
		w.Header().Set("Location", "http://"+listener.Addr().String()+"/mcp")
		w.WriteHeader(http.StatusTemporaryRedirect)
		return true
	}
	if reason, _ := fixture.run(t); !strings.Contains(reason, "HTTP 307") {
		t.Fatalf("hook should block on a redirect: %q", reason)
	}
	select {
	case <-reached:
		t.Fatal("hook sent a request to the redirect target")
	default:
	}
}

func TestExecutorHookFailsClosed(t *testing.T) {
	contents, err := os.ReadFile(filepath.Join("..", "..", "files", "home", ".agents", "skills", "executor", "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command   string
				Timeout   int
				OnFailure string
			}
		}
	}
	if err := json.Unmarshal(contents, &config); err != nil {
		t.Fatal(err)
	}
	groups := config.Hooks["UserPromptSubmit"]
	if len(config.Hooks) != 1 || len(groups) != 1 || len(groups[0].Hooks) != 1 {
		t.Fatalf("want one UserPromptSubmit hook: %s", contents)
	}
	hook := groups[0].Hooks[0]
	if hook.Command != "${CLAUDE_PLUGIN_ROOT}/scripts/check-executor" || hook.Timeout != 5 || hook.OnFailure != "block" {
		t.Fatalf("hook must block when it fails within 5 seconds: %+v", hook)
	}
}
