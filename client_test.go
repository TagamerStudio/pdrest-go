package pdrest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var testCtx = context.Background()

func newTestClient(t *testing.T, serverURL string) *Client {
	client, err := NewClient(serverURL, "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	return client
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("failed to encode response: %v", err)
	}
}

func rejectRequest(t *testing.T, w http.ResponseWriter, format string, args ...any) {
	t.Helper()
	t.Errorf(format, args...)
	w.WriteHeader(http.StatusBadRequest)
}

func TestNewClient_NormalizesBaseURL(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client == nil {
		t.Fatal("expected client not nil")
	}
}

func TestNewClient_RequiresBearerToken(t *testing.T) {
	_, err := NewClient("127.0.0.1", "")
	if err == nil {
		t.Fatal("expected error when bearer token is empty")
	}
}

func TestNewClient_TrimsBearerToken(t *testing.T) {
	client, err := NewClient("127.0.0.1", "  token123  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.bearerToken != "token123" {
		t.Fatalf("expected trimmed token, got %q", client.bearerToken)
	}
}

func TestNewClient_RejectsWhitespaceOnlyBearerToken(t *testing.T) {
	if _, err := NewClient("127.0.0.1", "   "); err == nil {
		t.Fatal("expected error when bearer token is whitespace-only")
	}
}

func TestNewClient_TimeoutAppliedRegardlessOfOptionOrder(t *testing.T) {
	tests := []struct {
		name  string
		build func(*http.Client) []Option
	}{
		{
			name: "timeout first",
			build: func(injected *http.Client) []Option {
				return []Option{WithTimeout(5 * time.Second), WithHTTPClient(injected)}
			},
		},
		{
			name: "http client first",
			build: func(injected *http.Client) []Option {
				return []Option{WithHTTPClient(injected), WithTimeout(5 * time.Second)}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			injected := &http.Client{}
			client, err := NewClient("127.0.0.1", "token123", tt.build(injected)...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if client.httpClient.Timeout != 5*time.Second {
				t.Fatalf("expected timeout %v, got %v", 5*time.Second, client.httpClient.Timeout)
			}
			if client.httpClient == injected {
				t.Fatal("expected a shallow copy of the injected http client")
			}
			if injected.Timeout != 0 {
				t.Fatalf("injected client timeout was modified: %v", injected.Timeout)
			}
		})
	}
}

func TestNewClient_InvalidOptionsDoNotMutateInjectedClient(t *testing.T) {
	tests := []struct {
		name  string
		build func(*http.Client) []Option
	}{
		{
			name: "invalid timeout",
			build: func(injected *http.Client) []Option {
				return []Option{WithHTTPClient(injected), WithTimeout(0)}
			},
		},
		{
			name: "invalid origin after valid timeout",
			build: func(injected *http.Client) []Option {
				return []Option{WithHTTPClient(injected), WithTimeout(5 * time.Second), WithOrigin("bad\rhost")}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			injected := &http.Client{Timeout: 7 * time.Second}
			if _, err := NewClient("127.0.0.1", "token123", tt.build(injected)...); err == nil {
				t.Fatal("expected error")
			}
			if injected.Timeout != 7*time.Second {
				t.Fatalf("injected client timeout was modified: %v", injected.Timeout)
			}
		})
	}
}

func TestNewClient_KeepsInjectedClientTimeout(t *testing.T) {
	injected := &http.Client{Timeout: 7 * time.Second}
	client, err := NewClient("127.0.0.1", "token123", WithHTTPClient(injected))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.httpClient != injected || client.httpClient.Timeout != 7*time.Second {
		t.Fatalf("unexpected http client: %+v", client.httpClient)
	}
}

func TestNewClient_ExplicitDefaultTimeoutAppliedToInjectedClient(t *testing.T) {
	transport := &http.Transport{}
	injected := &http.Client{Transport: transport}
	client, err := NewClient("127.0.0.1", "token123", WithHTTPClient(injected), WithTimeout(30*time.Second))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.httpClient == injected || client.httpClient.Timeout != 30*time.Second ||
		client.httpClient.Transport != transport {
		t.Fatalf("unexpected http client: %+v", client.httpClient)
	}
	if injected.Timeout != 0 || injected.Transport != transport {
		t.Fatalf("injected http client was modified: %+v", injected)
	}
}

func TestNewClient_RejectsNonPositiveTimeout(t *testing.T) {
	for _, timeout := range []time.Duration{0, -1 * time.Second} {
		if _, err := NewClient("127.0.0.1", "token123", WithTimeout(timeout)); err == nil {
			t.Fatalf("expected error for timeout %v", timeout)
		}
	}
}

func TestNewClient_KeepsInjectedZeroTimeoutWithoutWithTimeout(t *testing.T) {
	injected := &http.Client{}
	client, err := NewClient("127.0.0.1", "token123", WithHTTPClient(injected))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.httpClient != injected || client.httpClient.Timeout != 0 {
		t.Fatalf("unexpected http client: %+v", client.httpClient)
	}
}

func TestNewClient_RejectsInvalidHeaderValues(t *testing.T) {
	for _, token := range []string{"tok\nen", "tok\rden", "tok\x00en", "tok\x7fen"} {
		if _, err := NewClient("127.0.0.1", token); err == nil {
			t.Fatalf("expected error for bearer token %q", token)
		}
	}
	if _, err := NewClient("127.0.0.1", "token123", WithOrigin("http://ho\rst")); err == nil {
		t.Fatal("expected error for origin with control characters")
	}
}

func TestNewClient_FallsBackWhenDefaultTransportIsNotHTTPTransport(t *testing.T) {
	original := http.DefaultTransport
	http.DefaultTransport = errorRoundTripper{}
	defer func() {
		http.DefaultTransport = original
	}()

	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := client.httpClient.Transport.(*http.Transport); !ok {
		t.Fatalf("expected *http.Transport fallback, got %T", client.httpClient.Transport)
	}
}

func TestNewClient_InternalTransportIgnoresProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	transport, ok := client.httpClient.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", client.httpClient.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("expected internal transport to ignore environment proxies")
	}
}

func TestNewClient_DoesNotMutateDefaultTransport(t *testing.T) {
	defaultTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport default, got %T", http.DefaultTransport)
	}
	hadProxy := defaultTransport.Proxy != nil
	maxIdleConnsPerHost := defaultTransport.MaxIdleConnsPerHost

	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	transport, ok := client.httpClient.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", client.httpClient.Transport)
	}
	if transport == defaultTransport {
		t.Fatal("expected internal client to clone the default transport")
	}
	if (defaultTransport.Proxy != nil) != hadProxy {
		t.Fatal("NewClient mutated http.DefaultTransport proxy policy")
	}
	if defaultTransport.MaxIdleConnsPerHost != maxIdleConnsPerHost {
		t.Fatalf("NewClient mutated http.DefaultTransport MaxIdleConnsPerHost: got %d want %d",
			defaultTransport.MaxIdleConnsPerHost, maxIdleConnsPerHost)
	}
}

func TestNewClient_PreservesInjectedTransportProxyPolicy(t *testing.T) {
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment}
	injected := &http.Client{Transport: transport}
	client, err := NewClient("127.0.0.1", "token123", WithHTTPClient(injected))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.httpClient != injected || client.httpClient.Transport != transport {
		t.Fatalf("expected injected client to be preserved: %+v", client.httpClient)
	}
	if transport.Proxy == nil {
		t.Fatal("expected injected transport proxy policy to be preserved")
	}
}

func TestClient_ContextCanceledBeforeRequest(t *testing.T) {
	client := newTestClient(t, "http://127.0.0.1:1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.GetVersion(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestClient_ContextCanceledInFlight(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		_, err := client.GetVersion(ctx)
		errCh <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach server")
	}
	cancel()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request did not return after cancellation")
	}
}

func TestClient_ContextDeadlineExceeded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := client.GetVersion(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
}

func TestClient_WithTimeoutExpires(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL, "token123", WithTimeout(50*time.Millisecond))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, err = client.GetVersion(context.Background())
	if err == nil {
		t.Fatal("expected timeout error")
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestAPIError_Error(t *testing.T) {
	err := &APIError{
		StatusCode:   401,
		Method:       "GET",
		Path:         "/version",
		ResponseBody: "Unauthorized.",
	}

	got := err.Error()
	if got == "" {
		t.Fatal("expected non-empty error string")
	}
}

func TestClient_SendPlayerMessage_Validation(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	if _, err := client.SendPlayerMessage(testCtx, &SendPlayerMessageRequest{Message: "hi", UserID: "a"}); err == nil {
		t.Fatal("expected error when SendType is missing")
	}
	if _, err := client.SendPlayerMessage(testCtx, &SendPlayerMessageRequest{SendType: "PlayerChat", UserID: "a"}); err == nil {
		t.Fatal("expected error when Message is missing")
	}
	if _, err := client.SendPlayerMessage(testCtx, &SendPlayerMessageRequest{SendType: "PlayerChat", Message: "hi"}); err == nil {
		t.Fatal("expected error when neither UserID nor UserIDs is set")
	}
	if _, err := client.SendPlayerMessage(testCtx, &SendPlayerMessageRequest{SendType: "PlayerChat", Message: "hi", UserID: "a", UserIDs: []string{"b"}}); err == nil {
		t.Fatal("expected error when both UserID and UserIDs are set")
	}
	if _, err := client.SendPlayerMessage(testCtx, &SendPlayerMessageRequest{SendType: "PlayerChat", Message: "hi", UserID: "   "}); err == nil {
		t.Fatal("expected error when UserID is whitespace-only")
	}
	if _, err := client.SendPlayerMessage(testCtx, &SendPlayerMessageRequest{SendType: "PlayerChat", Message: "hi", UserIDs: []string{"a", " "}}); err == nil {
		t.Fatal("expected error when UserIDs contains an empty entry")
	}
	if _, err := client.SendPlayerMessage(testCtx, &SendPlayerMessageRequest{SendType: "PlayerChat", Message: "hi", UserIDs: []string{"a", "a"}}); err == nil {
		t.Fatal("expected error when UserIDs contains duplicate entries")
	}
}

func TestClient_BroadcastAndAlert_RequireMessage(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	for _, message := range []string{"", "   "} {
		if _, err := client.Broadcast(testCtx, message); err == nil {
			t.Fatalf("expected error for Broadcast with message %q", message)
		}
		if _, err := client.Alert(testCtx, message); err == nil {
			t.Fatalf("expected error for Alert with message %q", message)
		}
	}
}

func TestResponseSnippet_UTF8SafeTruncation(t *testing.T) {
	long := strings.Repeat("€", 342)
	snippet := responseSnippet([]byte(long))
	if !utf8.ValidString(snippet) {
		t.Fatal("snippet must be valid UTF-8")
	}
	if len(snippet) != 1023+3 {
		t.Fatalf("unexpected snippet length: %d", len(snippet))
	}
}

func TestClient_ResponseBodyTooLarge(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, strings.Repeat("a", maxResponseBody+1))
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	_, err := client.GetVersion(testCtx)
	if err == nil {
		t.Fatal("expected error for oversized response body")
	}
	if !strings.Contains(err.Error(), "maximum size") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestClient_ErrorResponseBodyTruncated(t *testing.T) {
	envelope := `{"Error":{"Code":"ERROR_CODE","Message":"too large","Details":"` +
		strings.Repeat("a", maxErrorBodyBytes) + `"}}`
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, envelope)
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	_, err := client.GetVersion(testCtx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("unexpected api error: %+v", apiErr)
	}
	if apiErr.Envelope != nil {
		t.Fatalf("expected nil envelope for truncated error body, got %+v", apiErr.Envelope)
	}
	body, ok := apiErr.ResponseBody.(string)
	if !ok || len(body) != maxErrorBodyBytes {
		t.Fatalf("expected %d-byte body string, got %T (len %d)", maxErrorBodyBytes, apiErr.ResponseBody, len(body))
	}
}

func TestClient_ErrorResponseBodyTruncatedUTF8(t *testing.T) {
	body := strings.Repeat("€", maxErrorBodyBytes/3+1)
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, body)
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	_, err := client.GetVersion(testCtx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.Envelope != nil {
		t.Fatalf("expected nil envelope for truncated error body, got %+v", apiErr.Envelope)
	}
	got, ok := apiErr.ResponseBody.(string)
	if !ok {
		t.Fatalf("expected string body, got %T", apiErr.ResponseBody)
	}
	want := strings.Repeat("€", maxErrorBodyBytes/3) + "\uFFFD"
	if got != want {
		t.Fatalf("unexpected truncated body: got len %d, want len %d", len(got), len(want))
	}
	if !utf8.ValidString(got) || !utf8.ValidString(apiErr.Error()) {
		t.Fatal("expected valid UTF-8 in error body and message")
	}
}

func TestGuildStorage_UnknownNonObjectKeyIgnored(t *testing.T) {
	var storage GuildStorage
	data := []byte(`{"container_id": "cont-1", "current": 1, "max": 100, "available": true, "0": {"item_id": "Money", "count": 5}}`)
	if err := json.Unmarshal(data, &storage); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if storage.ContainerID != "cont-1" || storage.Current != 1 || storage.Max != 100 {
		t.Fatalf("unexpected storage: %+v", storage)
	}
	if len(storage.Slots) != 1 {
		t.Fatalf("unexpected slots: %+v", storage.Slots)
	}
	if slot := storage.Slots["0"]; slot.ItemID != "Money" || slot.Count != 5 {
		t.Fatalf("unexpected slot: %+v", storage.Slots)
	}
}

func TestGuildStorage_UnknownObjectKeyIgnored(t *testing.T) {
	var storage GuildStorage
	data := []byte(`{"container_id": "cont-1", "notes": {"text": "x"}, "0": {"item_id": "Money", "count": 5}}`)
	if err := json.Unmarshal(data, &storage); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(storage.Slots) != 1 {
		t.Fatalf("unexpected slots: %+v", storage.Slots)
	}
	if slot := storage.Slots["0"]; slot.ItemID != "Money" || slot.Count != 5 {
		t.Fatalf("unexpected slot: %+v", storage.Slots)
	}
}

func TestClient_EmptyPathParamsRejected(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	tests := []struct {
		name string
		call func() error
	}{
		{"GetGuild", func() error { _, err := client.GetGuild(testCtx, ""); return err }},
		{"GetPlayer", func() error { _, err := client.GetPlayer(testCtx, ""); return err }},
		{"GetPals", func() error { _, err := client.GetPals(testCtx, ""); return err }},
		{"GetItems", func() error { _, err := client.GetItems(testCtx, ""); return err }},
		{"GetTechs", func() error { _, err := client.GetTechs(testCtx, ""); return err }},
		{"GetProgression", func() error { _, err := client.GetProgression(testCtx, ""); return err }},
		{"GiveItems", func() error { _, err := client.GiveItems(testCtx, "", GiveItem{ItemID: "Money", Count: 1}); return err }},
		{"GivePals", func() error {
			_, err := client.GivePals(testCtx, "", GivePal{PalID: "Pengullet", Level: 1})
			return err
		}},
		{"GivePalTemplates", func() error { _, err := client.GivePalTemplates(testCtx, "", "Lamball.json"); return err }},
		{"GivePalEggs", func() error {
			_, err := client.GivePalEggs(testCtx, "", GivePalEgg{EggID: "PalEgg_Fire_01", PalID: "Foxparks"})
			return err
		}},
		{"GiveProgression", func() error {
			_, err := client.GiveProgression(testCtx, "", GiveProgressionRequest{EXP: 100})
			return err
		}},
		{"LearnTech", func() error { _, err := client.LearnTech(testCtx, "", "Technology_1"); return err }},
		{"ForgetTech", func() error { _, err := client.ForgetTech(testCtx, "", "Technology_1"); return err }},
		{"DeleteBase", func() error { _, err := client.DeleteBase(testCtx, ""); return err }},
		{"Ban", func() error { _, err := client.Ban(testCtx, "", "reason", false); return err }},
		{"Unban", func() error { _, err := client.Unban(testCtx, "", "reason"); return err }},
		{"BanIP", func() error { _, err := client.BanIP(testCtx, "", nil); return err }},
		{"UnbanIP", func() error { _, err := client.UnbanIP(testCtx, "", nil); return err }},
		{"Kick", func() error { _, err := client.Kick(testCtx, "", "reason"); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); err == nil {
				t.Fatal("expected error for empty identifier")
			}
		})
	}
}

func TestClient_WhitespacePathParts(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	tests := []struct {
		name string
		call func() error
	}{
		{"GetGuild", func() error { _, err := client.GetGuild(testCtx, "   "); return err }},
		{"GetPlayer", func() error { _, err := client.GetPlayer(testCtx, "   "); return err }},
		{"GetPals", func() error { _, err := client.GetPals(testCtx, "   "); return err }},
		{"GetItems", func() error { _, err := client.GetItems(testCtx, "   "); return err }},
		{"GetTechs", func() error { _, err := client.GetTechs(testCtx, "   "); return err }},
		{"GetProgression", func() error { _, err := client.GetProgression(testCtx, "   "); return err }},
		{"GiveItems", func() error {
			_, err := client.GiveItems(testCtx, "   ", GiveItem{ItemID: "Money", Count: 1})
			return err
		}},
		{"GivePals", func() error {
			_, err := client.GivePals(testCtx, "   ", GivePal{PalID: "Pengullet", Level: 1})
			return err
		}},
		{"GivePalTemplates", func() error { _, err := client.GivePalTemplates(testCtx, "   ", "Lamball.json"); return err }},
		{"GivePalEggs", func() error {
			_, err := client.GivePalEggs(testCtx, "   ", GivePalEgg{EggID: "PalEgg_Fire_01", PalID: "Foxparks"})
			return err
		}},
		{"GiveProgression", func() error {
			_, err := client.GiveProgression(testCtx, "   ", GiveProgressionRequest{EXP: 100})
			return err
		}},
		{"LearnTech", func() error { _, err := client.LearnTech(testCtx, "   ", "Technology_1"); return err }},
		{"ForgetTech", func() error { _, err := client.ForgetTech(testCtx, "   ", "Technology_1"); return err }},
		{"Ban", func() error { _, err := client.Ban(testCtx, "   ", "reason", false); return err }},
		{"Unban", func() error { _, err := client.Unban(testCtx, "   ", "reason"); return err }},
		{"BanIP", func() error { _, err := client.BanIP(testCtx, "   ", nil); return err }},
		{"UnbanIP", func() error { _, err := client.UnbanIP(testCtx, "   ", nil); return err }},
		{"Kick", func() error { _, err := client.Kick(testCtx, "   ", "reason"); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); err == nil {
				t.Fatal("expected error for whitespace-only identifier")
			}
		})
	}
}

func TestClient_DotPathSegmentsRejected(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	for _, value := range []string{".", "..", " . "} {
		t.Run(value, func(t *testing.T) {
			tests := []struct {
				name string
				call func() error
			}{
				{"GetGuild", func() error { _, err := client.GetGuild(testCtx, value); return err }},
				{"GetPlayer", func() error { _, err := client.GetPlayer(testCtx, value); return err }},
				{"GiveItems", func() error {
					_, err := client.GiveItems(testCtx, value, GiveItem{ItemID: "Money", Count: 1})
					return err
				}},
				{"BanIP", func() error { _, err := client.BanIP(testCtx, value, nil); return err }},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					if err := tt.call(); err == nil {
						t.Fatal("expected error for dot segment identifier")
					}
				})
			}
		})
	}
}

func TestClient_PathPartTrimsWhitespace(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/player/player123", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, playerResponse{Player: PlayerInfo{Name: "Alice"}})
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	result, err := client.GetPlayer(testCtx, "  player123  ")
	if err != nil {
		t.Fatalf("GetPlayer failed: %v", err)
	}
	if result.Name != "Alice" {
		t.Fatalf("unexpected player: %+v", result)
	}
}

func TestClient_PathPartEscapesSpecialCharacters(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	got, err := client.pathPart("identifier", "a/b?c#d%e f")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	const want = "a%2Fb%3Fc%23d%25e%20f"
	if got != want {
		t.Fatalf("unexpected path part: got %q want %q", got, want)
	}
}

func TestForgottenTechs_UnmarshalJSON(t *testing.T) {
	var response ForgetTechResponse

	if err := json.Unmarshal([]byte(`{"Forgotten": ["Technology_A", "Technology_B"]}`), &response); err != nil {
		t.Fatalf("failed to decode array forgotten: %v", err)
	}
	if response.Forgotten.All || len(response.Forgotten.IDs) != 2 || response.Forgotten.IDs[0] != "Technology_A" {
		t.Fatalf("unexpected array forgotten: %+v", response.Forgotten)
	}

	if err := json.Unmarshal([]byte(`{"Forgotten": "Technology_A"}`), &response); err != nil {
		t.Fatalf("failed to decode single forgotten: %v", err)
	}
	if response.Forgotten.All || len(response.Forgotten.IDs) != 1 || response.Forgotten.IDs[0] != "Technology_A" {
		t.Fatalf("unexpected single forgotten: %+v", response.Forgotten)
	}

	if err := json.Unmarshal([]byte(`{"Forgotten": "all"}`), &response); err != nil {
		t.Fatalf("failed to decode lowercase all: %v", err)
	}
	if !response.Forgotten.All {
		t.Fatalf("unexpected lowercase all forgotten: %+v", response.Forgotten)
	}

	if err := json.Unmarshal([]byte(`{"Forgotten": 123}`), &response); err == nil {
		t.Fatal("expected error for non-string non-array forgotten")
	}

	if err := json.Unmarshal([]byte(`{"Forgotten": null}`), &response); err != nil {
		t.Fatalf("failed to decode null forgotten: %v", err)
	}
	if response.Forgotten.All || len(response.Forgotten.IDs) != 0 {
		t.Fatalf("unexpected null forgotten: %+v", response.Forgotten)
	}

	if err := json.Unmarshal([]byte(`{"Forgotten": ""}`), &response); err != nil {
		t.Fatalf("failed to decode empty forgotten: %v", err)
	}
	if response.Forgotten.All || len(response.Forgotten.IDs) != 0 {
		t.Fatalf("unexpected empty forgotten: %+v", response.Forgotten)
	}
}

func TestClient_DeleteBase_RejectsNonGUID(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	for _, identifier := range []string{"camp-1", "13b9e8d7", "13b9e8d7-4f2c-42a1-b79e-fc2a9186e4d5-extra"} {
		if _, err := client.DeleteBase(testCtx, identifier); err == nil {
			t.Fatalf("expected error for non-GUID identifier %q", identifier)
		}
	}
}

func TestClient_SummonPal_WithTemplate(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/summon/pal", func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			rejectRequest(t, w, "failed to decode request: %v", err)
			return
		}
		if payload["PalTemplate"] != "ArenaBoss.json" {
			rejectRequest(t, w, "unexpected template: %+v", payload)
			return
		}
		if _, ok := payload["PalID"]; ok {
			rejectRequest(t, w, "unexpected palID: %+v", payload)
			return
		}
		for _, key := range []string{"X", "Y", "Z"} {
			if _, ok := payload[key]; !ok {
				rejectRequest(t, w, "missing coordinate %s: %+v", key, payload)
				return
			}
		}
		writeJSON(t, w, SummonPalResponse{Summoned: SummonedPal{Type: "Pal", PalTemplate: "ArenaBoss.json"}})
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	result, err := client.SummonPal(testCtx, &SummonPalRequest{PalTemplate: "ArenaBoss.json"})
	if err != nil {
		t.Fatalf("SummonPal failed: %v", err)
	}
	if result.Summoned.PalTemplate != "ArenaBoss.json" {
		t.Fatalf("unexpected summon response: %+v", result.Summoned)
	}
}

func TestClient_Summon_Validation(t *testing.T) {
	client, err := NewClient("127.0.0.1", "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	if _, err := client.SummonPal(testCtx, nil); err == nil {
		t.Fatal("expected error for nil pal request")
	}
	if _, err := client.SummonPal(testCtx, &SummonPalRequest{X: 1}); err == nil {
		t.Fatal("expected error when neither PalID nor PalTemplate is provided")
	}
	if _, err := client.SummonPal(testCtx, &SummonPalRequest{PalID: "Foxparks", PalTemplate: "Foxparks.json"}); err == nil {
		t.Fatal("expected error when both PalID and PalTemplate are provided")
	}
	if _, err := client.SummonPal(testCtx, &SummonPalRequest{PalID: "Foxparks", DisableStatuses: []string{"Burn", " "}}); err == nil {
		t.Fatal("expected error for empty disable status entry")
	}
	if _, err := client.SummonNPC(testCtx, nil); err == nil {
		t.Fatal("expected error for nil npc request")
	}
	if _, err := client.SummonNPC(testCtx, &SummonNPCRequest{}); err == nil {
		t.Fatal("expected error for empty npc id")
	}
	if _, err := client.SummonNPC(testCtx, &SummonNPCRequest{NPCID: "   "}); err == nil {
		t.Fatal("expected error for whitespace-only npc id")
	}
}

func TestClient_GiveProgression_Relics(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/give/progression/player123", func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			rejectRequest(t, w, "failed to decode request: %v", err)
			return
		}
		relics, ok := payload["Relics"].(map[string]any)
		if !ok || relics["CapturePower"] != float64(5) {
			rejectRequest(t, w, "unexpected relics payload: %+v", payload)
			return
		}
		writeJSON(t, w, map[string]any{
			"Granted": map[string]any{"Relics": map[string]any{"CapturePower": 5}},
		})
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	result, err := client.GiveProgression(testCtx, "player123", GiveProgressionRequest{Relics: map[string]int{"CapturePower": 5}})
	if err != nil {
		t.Fatalf("GiveProgression failed: %v", err)
	}
	if result.Granted.Relics["CapturePower"] != 5 {
		t.Fatalf("unexpected grant result: %+v", result)
	}
}

func TestClient_EmptySuccessBody(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	if _, err := client.GetVersion(testCtx); err == nil {
		t.Fatal("expected error for empty 2xx body")
	}
}

func TestClient_NonJSONSuccessBody(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "OK")
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	_, err := client.GetVersion(testCtx)
	if err == nil {
		t.Fatal("expected error for non-JSON 2xx body")
	}
	if !strings.Contains(err.Error(), "OK") {
		t.Fatalf("expected body context in error, got: %v", err)
	}
}

func TestClient_NullSuccessBody(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "null")
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	if _, err := client.GetVersion(testCtx); err == nil {
		t.Fatal("expected error for null 2xx body")
	}
}

func TestClient_RedirectStatusIsError(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(http.StatusFound)
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	internalClient, err := NewClient(srv.URL, "token123")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	_, err = internalClient.GetVersion(testCtx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusFound {
		t.Fatalf("expected *APIError with status 302 from the internal client, got: %v", err)
	}

	client, err := NewClient(srv.URL, "token123", WithHTTPClient(&http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	_, err = client.GetVersion(testCtx)
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusFound {
		t.Fatalf("expected *APIError with status 302 from the injected client, got: %v", err)
	}
}

func TestClient_InjectedClientFollowsRedirects(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/redirected", http.StatusFound)
	})
	handler.HandleFunc("/redirected", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, versionResponse{Version: VersionInfo{Major: 1}})
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client, err := NewClient(srv.URL, "token123", WithHTTPClient(&http.Client{}))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	version, err := client.GetVersion(testCtx)
	if err != nil {
		t.Fatalf("expected injected client to follow redirect: %v", err)
	}
	if version.Major != 1 {
		t.Fatalf("unexpected version: %+v", version)
	}
}

func TestClient_APIErrorEnvelope(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(t, w, map[string]any{
			"Error": map[string]any{
				"Code":    "INVALID_REQUEST",
				"Message": "bad request",
				"Details": map[string]any{},
			},
		})
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	_, err := client.GetVersion(testCtx)
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.StatusCode != http.StatusBadRequest || apiErr.Method != http.MethodGet {
		t.Fatalf("unexpected api error: %+v", apiErr)
	}
	if apiErr.Envelope == nil || apiErr.Envelope.Error.Code != "INVALID_REQUEST" || apiErr.Envelope.Error.Message != "bad request" {
		t.Fatalf("unexpected error envelope: %+v", apiErr.Envelope)
	}
	body, ok := apiErr.ResponseBody.(map[string]any)
	if !ok || body["Error"] == nil {
		t.Fatalf("unexpected error body: %+v", apiErr.ResponseBody)
	}
}

func TestErrorFromResponse_EmptyEnvelopeCode(t *testing.T) {
	err := errorFromResponse(http.MethodGet, "/version",
		[]byte(`{"Error":{"Code":"","Message":"bad request","Details":{}}}`),
		http.StatusBadRequest)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.Envelope != nil {
		t.Fatalf("expected nil envelope for empty Error.Code, got %+v", apiErr.Envelope)
	}
	body, ok := apiErr.ResponseBody.(map[string]any)
	if !ok || body["Error"] == nil {
		t.Fatalf("unexpected error body: %+v", apiErr.ResponseBody)
	}
}

func TestErrorFromResponse_InvalidUTF8Body(t *testing.T) {
	err := errorFromResponse(http.MethodGet, "/version", []byte{0xff, 'b', 'a', 'd'}, http.StatusBadRequest)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.Envelope != nil {
		t.Fatalf("expected nil envelope for invalid UTF-8 body, got %+v", apiErr.Envelope)
	}
	body, ok := apiErr.ResponseBody.(string)
	if !ok {
		t.Fatalf("expected string body, got %T", apiErr.ResponseBody)
	}
	if body != "\uFFFDbad" {
		t.Fatalf("unexpected sanitized body: %q", body)
	}
	if !utf8.ValidString(body) || !utf8.ValidString(apiErr.Error()) {
		t.Fatal("expected valid UTF-8 in error body and message")
	}
}

func TestNewClient_RejectsInvalidBaseURLs(t *testing.T) {
	if _, err := NewClient("", "token123"); err == nil {
		t.Fatal("expected error for empty base URL")
	}
	if _, err := NewClient("://bad", "token123"); err == nil {
		t.Fatal("expected error for invalid base URL")
	}
}

func TestNewClient_BaseURLErrorsDoNotLeakSecrets(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantMsg string
	}{
		{"invalid escape", "http://user:secret@host:17993/%zz", "invalid URL escape"},
		{"invalid port", "http://user:secret@host:abc", "invalid port"},
		{"userinfo", "http://user:secret@host:17993", "userinfo"},
		{"query token", "http://host:17993?token=secret", "query string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewClient(tt.raw, "token123")
			if err == nil {
				t.Fatalf("expected error for %q", tt.raw)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatalf("error leaks secret for %q: %v", tt.raw, err)
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("error %q does not mention %q", err, tt.wantMsg)
			}
		})
	}
}

func TestClient_WithOriginSendsHeader(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Origin"); got != "http://127.0.0.1" {
			rejectRequest(t, w, "unexpected origin header: %q", got)
			return
		}
		writeJSON(t, w, versionResponse{Version: VersionInfo{Major: 1}})
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client, err := NewClient(srv.URL, "token123", WithOrigin(" http://127.0.0.1 "))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	defer func() {
		_ = client.Close()
	}()

	if _, err := client.GetVersion(testCtx); err != nil {
		t.Fatalf("GetVersion failed: %v", err)
	}
}

type errorRoundTripper struct{}

func (errorRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("transport failure")
}

type errorReadCloser struct{}

func (errorReadCloser) Read([]byte) (int, error) { return 0, errors.New("read failure") }
func (errorReadCloser) Close() error             { return nil }

type failingReadRoundTripper struct{}

func (failingReadRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: errorReadCloser{}, Header: make(http.Header)}, nil
}

type failingErrorReadRoundTripper struct{}

func (failingErrorReadRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusInternalServerError, Body: errorReadCloser{}, Header: make(http.Header)}, nil
}

func TestClient_Request_TransportErrors(t *testing.T) {
	doErrClient, err := NewClient("http://127.0.0.1:1", "token123", WithHTTPClient(&http.Client{Transport: errorRoundTripper{}}))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	if _, err := doErrClient.GetVersion(testCtx); err == nil {
		t.Fatal("expected error when the transport fails")
	}

	readErrClient, err := NewClient("http://127.0.0.1:1", "token123", WithHTTPClient(&http.Client{Transport: failingReadRoundTripper{}}))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	if _, err := readErrClient.GetVersion(testCtx); err == nil {
		t.Fatal("expected error when the response body read fails")
	}

	errorReadErrClient, err := NewClient("http://127.0.0.1:1", "token123", WithHTTPClient(&http.Client{Transport: failingErrorReadRoundTripper{}}))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	if _, err := errorReadErrClient.GetVersion(testCtx); err == nil {
		t.Fatal("expected error when the error response body read fails")
	} else {
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T", err)
		}
		if apiErr.StatusCode != http.StatusInternalServerError {
			t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, apiErr.StatusCode)
		}
	}
}

func TestClient_Request_InvalidInputs(t *testing.T) {
	client := newTestClient(t, "http://127.0.0.1:1")

	if _, err := client.request(testCtx, http.MethodPost, "/give/items/p", make(chan int)); err == nil {
		t.Fatal("expected error when the request body cannot be marshaled")
	}
	if _, err := client.request(testCtx, http.MethodGet, "/bad%zz", nil); err == nil {
		t.Fatal("expected error when the request URL is invalid")
	}
}

func TestClient_NonJSONErrorBody(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "boom")
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	_, err := client.GetVersion(testCtx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("unexpected api error: %+v", apiErr)
	}
	if body, ok := apiErr.ResponseBody.(string); !ok || body != "boom" {
		t.Fatalf("unexpected error body: %+v", apiErr.ResponseBody)
	}
	if apiErr.Envelope != nil {
		t.Fatalf("unexpected error envelope: %+v", apiErr.Envelope)
	}
}

func TestClient_NonEnvelopeJSONErrorBody(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pdapi/version", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(t, w, map[string]any{"detail": "proxy error"})
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	_, err := client.GetVersion(testCtx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.Envelope != nil {
		t.Fatalf("unexpected error envelope: %+v", apiErr.Envelope)
	}
	body, ok := apiErr.ResponseBody.(map[string]any)
	if !ok || body["detail"] != "proxy error" {
		t.Fatalf("unexpected error body: %+v", apiErr.ResponseBody)
	}
}

func TestClient_SendPlayerMessage_NilRequestAndWhitespaceUserID(t *testing.T) {
	client := newTestClient(t, "http://127.0.0.1:1")

	if _, err := client.SendPlayerMessage(testCtx, nil); err == nil {
		t.Fatal("expected error for nil request")
	}
	if _, err := client.SendPlayerMessage(testCtx, &SendPlayerMessageRequest{SendType: "PlayerChat", Message: "hi", UserID: " ", UserIDs: []string{"b"}}); err == nil || err.Error() != "userID must not be empty" {
		t.Fatalf("expected whitespace-only UserID to be rejected with 'userID must not be empty', got: %v", err)
	}
}

func TestGuildStorage_UnmarshalJSON_Errors(t *testing.T) {
	var storage GuildStorage

	if err := json.Unmarshal([]byte(`[1,2]`), &storage); err == nil {
		t.Fatal("expected error for non-object JSON")
	}
	if err := json.Unmarshal([]byte(`{"container_id": 123}`), &storage); err == nil {
		t.Fatal("expected error for wrong-typed known key")
	}
	if err := json.Unmarshal([]byte(`{"0": {"item_id": 123}}`), &storage); err == nil {
		t.Fatal("expected error for wrong-typed slot fields")
	}
}

func TestGuildStorage_UnmarshalJSON_ResetsState(t *testing.T) {
	var storage GuildStorage
	if err := json.Unmarshal([]byte(`{"container_id": "cont-1", "0": {"item_id": "Money", "count": 5}}`), &storage); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(storage.Slots) != 1 || storage.ContainerID != "cont-1" {
		t.Fatalf("unexpected first decode: %+v", storage)
	}
	if err := json.Unmarshal([]byte(`{"container_id": "cont-2", "current": 3, "max": 10}`), &storage); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if storage.ContainerID != "cont-2" || storage.Current != 3 || storage.Max != 10 {
		t.Fatalf("unexpected fields after re-decode: %+v", storage)
	}
	if len(storage.Slots) != 0 {
		t.Fatalf("expected empty slots after re-decode, got: %+v", storage.Slots)
	}
}
