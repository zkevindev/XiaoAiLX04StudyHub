package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	ListenAddr       string
	DataDir          string
	MusicDir         string
	WebDir           string
	AdminPassword    string
	AdminMail        AdminMailConfig
	ReleasePublicKey string
	ReleaseProxyKey  string
	ReleaseOrigin    string
	ReleaseWorker    bool
	DeviceToken      string
	DeepSeekAPIKey   string
	DeepSeekBaseURL  string
	DeepSeekModel    string
	ASRBaseURL       string
	ASRAPIKey        string
	ASRModel         string
	ASRRealtimeURL   string
	ASRRealtimeKey   string
	VoiceProvider    string
	VoiceOpenAIKey   string
	VoiceOpenAIModel string
	VoiceOpenAIVoice string
	VoiceGeminiKey   string
	VoiceGeminiModel string
	VoiceGeminiVoice string
	VoiceMOSSKey     string
	VoiceMOSSModel   string
	VoiceMOSSVoice   string
}

type AdminMailConfig struct {
	Recipient string
	Address   string
	From      string
	Username  string
	Password  string
	TLSMode   string
}

func Load() Config {
	dataDir := getEnv("DATA_DIR", "./data")
	musicDir := getEnv("MUSIC_DIR", filepath.Join(dataDir, "music"))
	return Config{
		ListenAddr:       getEnv("LISTEN_ADDR", "127.0.0.1:8765"),
		DataDir:          dataDir,
		MusicDir:         musicDir,
		WebDir:           getEnv("WEB_DIR", "./web"),
		AdminPassword:    os.Getenv("ADMIN_PASSWORD"),
		ReleasePublicKey: os.Getenv("STUDYHUB_RELEASE_PUBLIC_KEY_PATH"),
		ReleaseProxyKey:  os.Getenv("STUDYHUB_RELEASE_PROXY_KEY_PATH"),
		ReleaseOrigin:    os.Getenv("STUDYHUB_RELEASE_ORIGIN"),
		ReleaseWorker:    os.Getenv("STUDYHUB_RELEASE_SUPERVISED") == "1",
		AdminMail: AdminMailConfig{
			Recipient: os.Getenv("ADMIN_RECOVERY_EMAIL"),
			Address:   os.Getenv("SMTP_ADDR"),
			From:      os.Getenv("SMTP_FROM"),
			Username:  os.Getenv("SMTP_USERNAME"),
			Password:  os.Getenv("SMTP_PASSWORD"),
			TLSMode:   getEnv("SMTP_TLS_MODE", "implicit"),
		},
		DeviceToken:      strings.TrimSpace(os.Getenv("DEVICE_TOKEN")),
		DeepSeekAPIKey:   os.Getenv("DEEPSEEK_API_KEY"),
		DeepSeekBaseURL:  getEnv("DEEPSEEK_BASE_URL", "https://api.deepseek.com/v1"),
		DeepSeekModel:    getEnv("DEEPSEEK_MODEL", "deepseek-chat"),
		ASRBaseURL:       os.Getenv("ASR_BASE_URL"),
		ASRAPIKey:        os.Getenv("ASR_API_KEY"),
		ASRModel:         getEnv("ASR_MODEL", "whisper-1"),
		ASRRealtimeURL:   os.Getenv("ASR_REALTIME_URL"),
		ASRRealtimeKey:   os.Getenv("ASR_REALTIME_API_KEY"),
		VoiceProvider:    getEnv("VOICE_PROVIDER", "cascade"),
		VoiceOpenAIKey:   os.Getenv("VOICE_OPENAI_API_KEY"),
		VoiceOpenAIModel: getEnv("VOICE_OPENAI_MODEL", "gpt-realtime"),
		VoiceOpenAIVoice: getEnv("VOICE_OPENAI_VOICE", "marin"),
		VoiceGeminiKey:   os.Getenv("VOICE_GEMINI_API_KEY"),
		VoiceGeminiModel: os.Getenv("VOICE_GEMINI_MODEL"),
		VoiceGeminiVoice: os.Getenv("VOICE_GEMINI_VOICE"),
		VoiceMOSSKey:     os.Getenv("VOICE_MOSS_API_KEY"),
		VoiceMOSSModel:   getEnv("VOICE_MOSS_MODEL", "moss-live-1.0"),
		VoiceMOSSVoice:   os.Getenv("VOICE_MOSS_VOICE"),
	}
}

// Validate prevents accidental exposure before opening the database or serving requests.
func (c Config) Validate() error {
	host, _, err := net.SplitHostPort(c.ListenAddr)
	if err != nil {
		return fmt.Errorf("invalid LISTEN_ADDR: %w", err)
	}
	addr, _ := netip.ParseAddr(host)
	if !addr.IsLoopback() && strings.TrimSpace(c.DeviceToken) == "" {
		return errors.New("DEVICE_TOKEN is required when LISTEN_ADDR is not a loopback IP")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
