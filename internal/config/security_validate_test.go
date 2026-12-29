package config

import (
	"strings"
	"testing"
)

func TestValidateGoogleOAuthNeedsStrongEncryptKey(t *testing.T) {
	cfg := &Config{}
	cfg.HTTP.Port = 8080
	cfg.Telegram.Token = "1:token"
	cfg.Google.OAuth.ClientID = "client"
	cfg.Google.OAuth.ClientSecret = "secret"
	cfg.EncryptKey = "short"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "encrypt_key") {
		t.Fatalf("short encrypt_key with google oauth: err = %v", err)
	}
	cfg.EncryptKey = strings.Repeat("k", 32)
	if err := cfg.Validate(); err != nil && strings.Contains(err.Error(), "encrypt_key") {
		t.Fatalf("strong encrypt_key rejected: %v", err)
	}
}
