package pdrest

import (
	"reflect"
	"strings"
	"testing"
)

func TestValidateItems(t *testing.T) {
	tests := []struct {
		name    string
		items   []GiveItem
		wantErr bool
	}{
		{"valid", []GiveItem{{ItemID: "Money", Count: 1}, {ItemID: "Wood", Count: 2}}, false},
		{"empty", nil, true},
		{"empty item id", []GiveItem{{Count: 1}}, true},
		{"zero count", []GiveItem{{ItemID: "Money"}}, true},
		{"negative count", []GiveItem{{ItemID: "Money", Count: -1}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateItems(tt.items)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateItems() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidatePals(t *testing.T) {
	tests := []struct {
		name    string
		pals    []GivePal
		wantErr bool
	}{
		{"valid", []GivePal{{PalID: "Pengullet", Level: 10}}, false},
		{"empty", nil, true},
		{"empty pal id", []GivePal{{Level: 1}}, true},
		{"zero level", []GivePal{{PalID: "Pengullet"}}, true},
		{"negative level", []GivePal{{PalID: "Pengullet", Level: -1}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePals(tt.pals)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validatePals() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateTemplates(t *testing.T) {
	if err := validateTemplates([]string{"Lamball.json", "Foxparks.json"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateTemplates(nil); err == nil {
		t.Fatal("expected error for empty list")
	}
	if err := validateTemplates([]string{""}); err == nil {
		t.Fatal("expected error for empty entry")
	}
}

func TestValidatePalEggs(t *testing.T) {
	tests := []struct {
		name    string
		eggs    []GivePalEgg
		wantErr bool
	}{
		{"pal id", []GivePalEgg{{EggID: "egg", PalID: "Foxparks", Level: 12}}, false},
		{"template", []GivePalEgg{{EggID: "egg", PalTemplate: "Foxparks.json"}}, false},
		{"zero level", []GivePalEgg{{EggID: "egg", PalID: "Foxparks"}}, false},
		{"empty", nil, true},
		{"empty egg id", []GivePalEgg{{PalID: "Foxparks"}}, true},
		{"both selectors", []GivePalEgg{{EggID: "egg", PalID: "Foxparks", PalTemplate: "Foxparks.json"}}, true},
		{"no selector", []GivePalEgg{{EggID: "egg"}}, true},
		{"negative level", []GivePalEgg{{EggID: "egg", PalID: "Foxparks", Level: -1}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePalEggs(tt.eggs)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validatePalEggs() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestTechnologyPayload(t *testing.T) {
	tests := []struct {
		name    string
		input   []string
		want    any
		wantErr bool
	}{
		{"single", []string{"Technology_ElecBaton"}, "Technology_ElecBaton", false},
		{"single all", []string{"All"}, "All", false},
		{"single lowercase all", []string{"all"}, "All", false},
		{"single mixed-case all", []string{"aLl"}, "All", false},
		{"multiple", []string{"A", "B"}, []string{"A", "B"}, false},
		{"all with others", []string{"All", "B"}, nil, true},
		{"lowercase all with others", []string{"all", "B"}, nil, true},
		{"empty", nil, nil, true},
		{"empty string", []string{""}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := technologyPayload(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateProgressionRequest(t *testing.T) {
	tests := []struct {
		name    string
		request GiveProgressionRequest
		wantErr bool
	}{
		{"exp", GiveProgressionRequest{EXP: 10}, false},
		{"technology points", GiveProgressionRequest{TechnologyPoints: 3}, false},
		{"ancient technology points", GiveProgressionRequest{AncientTechnologyPoints: 4}, false},
		{"relics", GiveProgressionRequest{Relics: map[string]int{"CapturePower": 5, "MoveSpeed": 2}}, false},
		{"empty", GiveProgressionRequest{}, true},
		{"empty relics", GiveProgressionRequest{Relics: map[string]int{}}, true},
		{"negative exp", GiveProgressionRequest{EXP: -5}, true},
		{"negative technology points", GiveProgressionRequest{TechnologyPoints: -1}, true},
		{"negative ancient technology points", GiveProgressionRequest{AncientTechnologyPoints: -1}, true},
		{"empty relic type", GiveProgressionRequest{Relics: map[string]int{"": 1}}, true},
		{"non-positive relic amount", GiveProgressionRequest{Relics: map[string]int{"CapturePower": 0}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateProgressionRequest(tt.request)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateProgressionRequest() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{"empty", "", "", true},
		{"whitespace", "   ", "", true},
		{"no scheme with port", "127.0.0.1:17993", "http://127.0.0.1:17993", false},
		{"no scheme no port", "127.0.0.1", "http://127.0.0.1:17993", false},
		{"explicit default port", "http://127.0.0.1:17993", "http://127.0.0.1:17993", false},
		{"https", "https://pd.example.com", "https://pd.example.com:443", false},
		{"https with port", "https://pd.example.com:17993", "https://pd.example.com:17993", false},
		{"custom port", "http://host.example:8080", "http://host.example:8080", false},
		{"ipv6", "http://[::1]:17993", "http://[::1]:17993", false},
		{"ipv6 no port", "http://[::1]", "http://[::1]:17993", false},
		{"ipv6 zone", "http://[fe80::1%25eth0]:17993", "http://[fe80::1%25eth0]:17993", false},
		{"fqdn trailing dot", "http://host.example.:17993", "http://host.example.:17993", false},
		{"hostname empty trailing label", "http://host.example..", "", true},
		{"unsupported scheme", "ftp://host", "", true},
		{"userinfo", "http://user:pass@host:17993", "", true},
		{"path", "http://host:17993/api", "", true},
		{"query", "http://host:17993?x=1", "", true},
		{"force query", "http://host:17993?", "", true},
		{"fragment", "http://host:17993#frag", "", true},
		{"missing host", "http://:17993", "", true},
		{"invalid hostname", "http://exa_mple.com", "", true},
		{"hostname starting dash", "http://-example.com", "", true},
		{"hostname label ending dash", "http://example-.com", "", true},
		{"hostname label too long", "http://" + strings.Repeat("a", 64) + ".com", "", true},
		{"hostname too long", "http://" + strings.Repeat("a", 254), "", true},
		{"invalid port", "http://host:abc", "", true},
		{"port out of range", "http://host:70000", "", true},
		{"zero port", "http://host:0", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeBaseURL(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("unexpected URL: got %q want %q", got, tt.want)
			}
		})
	}
}

func TestRedactUserinfo(t *testing.T) {
	if got := redactUserinfo("http://user:pass@host:17993"); got != "http://xxxxx@host:17993" {
		t.Fatalf("unexpected redacted URL: %q", got)
	}
	if got := redactUserinfo("no-scheme-value"); got != "no-scheme-value" {
		t.Fatalf("unexpected result without scheme: %q", got)
	}
	if got := redactUserinfo("http://host:17993"); got != "http://host:17993" {
		t.Fatalf("unexpected result without userinfo: %q", got)
	}
}

func TestValidatePort(t *testing.T) {
	if _, err := validatePort("17993"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, err := validatePort("017993"); err != nil || got != "17993" {
		t.Fatalf("expected canonical port, got %q, err %v", got, err)
	}
	if _, err := validatePort("-1"); err == nil {
		t.Fatal("expected signed port to be rejected")
	}
	if _, err := validatePort("abc"); err == nil {
		t.Fatal("expected non-numeric port to be rejected")
	}
	if _, err := validatePort("99999999999999999999"); err == nil {
		t.Fatal("expected overflowing port to be rejected")
	}
	if _, err := validatePort("0"); err == nil {
		t.Fatal("expected zero port to be rejected")
	}
	if _, err := validatePort("65536"); err == nil {
		t.Fatal("expected out-of-range port to be rejected")
	}
}
