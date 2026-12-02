package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
)

// Config はアプリケーション設定を保持します
type Config struct {
	Port           string
	FrontendOrigin string
	YouTubeAPIKey  string
	LogLevel       string
	GCSBucket      string
	APIKey         string
	// AutoReplyEnabled は自動返信を有効にするか。AUTO_REPLY_ENABLED=true のときだけ有効にする。
	AutoReplyEnabled bool
	// AutoReplyDailyLimit は 1 日 (太平洋時間の 0 時区切り) に bot が投稿する件数の上限。
	AutoReplyDailyLimit int
	// AutoReplyIntervalSec は bot の投稿と投稿の間隔 (秒)。
	AutoReplyIntervalSec int
	// Bot* は bot アカウントのログイン許可。3 つすべてがそろったときだけ投稿する。
	BotClientID     string
	BotClientSecret string
	BotRefreshToken string
	// SnapshotThrottleSec は配信の記録を GCS へ保存する最短の間隔 (秒)。
	// GCS の書き込みを無料枠 (月 5,000 回) に収めるため 300 秒にしている。停止の前には間隔に関係なく保存する。
	SnapshotThrottleSec int
}

// BotConfigured は bot アカウントのログイン許可がそろっているかを返します
func (c *Config) BotConfigured() bool {
	return c.BotClientID != "" && c.BotClientSecret != "" && c.BotRefreshToken != ""
}

// Load は環境変数から設定を読み込み、検証します
func Load() (*Config, error) {
	config := &Config{
		Port:           getEnv("PORT", "8080"),
		FrontendOrigin: os.Getenv("FRONTEND_ORIGIN"),
		YouTubeAPIKey:  os.Getenv("YT_API_KEY"),
		LogLevel:       getEnv("LOG_LEVEL", "info"),
		GCSBucket:      os.Getenv("GCS_BUCKET"),
		APIKey:         os.Getenv("API_KEY"),

		AutoReplyEnabled:     os.Getenv("AUTO_REPLY_ENABLED") == "true",
		AutoReplyDailyLimit:  getEnvInt("AUTO_REPLY_DAILY_LIMIT", 100),
		AutoReplyIntervalSec: getEnvInt("AUTO_REPLY_INTERVAL_SEC", 10),
		BotClientID:          os.Getenv("BOT_CLIENT_ID"),
		BotClientSecret:      os.Getenv("BOT_CLIENT_SECRET"),
		BotRefreshToken:      os.Getenv("BOT_REFRESH_TOKEN"),
		SnapshotThrottleSec:  getEnvInt("SNAPSHOT_THROTTLE_SEC", 300),
	}

	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return config, nil
}

// SetupLogger はログレベルに応じてログ設定を行います
func (c *Config) SetupLogger() {
	switch c.LogLevel {
	case "debug":
		log.SetFlags(log.LstdFlags | log.Lshortfile)
	case "info":
		log.SetFlags(log.LstdFlags)
	case "warn", "error":
		log.SetFlags(log.LstdFlags)
	default:
		log.SetFlags(log.LstdFlags)
	}

	log.Printf("Logger configured with level: %s", c.LogLevel)
}

// Validate は設定の妥当性を検証します
func (c *Config) Validate() error {
	// ポート番号の検証
	if port, err := strconv.Atoi(c.Port); err != nil || port < 1 || port > 65535 {
		return errors.New("PORT must be a valid port number (1-65535)")
	}

	// 環境変数の取得
	env := getEnv("GO_ENV", "development")

	// Cloud Run は K_SERVICE を必ず設定する。GO_ENV の設定を忘れても、
	// API_KEY が空のまま起動して全 endpoint が認証なしになることを防ぐ。
	if os.Getenv("K_SERVICE") != "" {
		env = "production"
	}

	// 本番環境での必須項目チェック
	if env == "production" {
		// YouTubeAPIKeyは本番環境では必須
		if c.YouTubeAPIKey == "" {
			return errors.New("YT_API_KEY is required in production environment")
		}

		// FrontendOriginは本番環境では必須（CORS設定のため）
		if c.FrontendOrigin == "" {
			return errors.New("FRONTEND_ORIGIN is required in production environment")
		}

		// APIKeyは本番環境では必須（共有key認証のため）
		if c.APIKey == "" {
			return errors.New("API_KEY is required in production environment")
		}
	}

	// ログレベルの検証
	validLogLevels := []string{"debug", "info", "warn", "error"}
	if !contains(validLogLevels, c.LogLevel) {
		return fmt.Errorf("LOG_LEVEL must be one of: %v", validLogLevels)
	}

	log.Printf("Config loaded successfully:")
	log.Printf("  Environment: %s", env)
	log.Printf("  Port: %s", c.Port)
	log.Printf("  Frontend Origin: %s", maskString(c.FrontendOrigin))
	log.Printf("  YouTube API Key: %s", maskString(c.YouTubeAPIKey))
	log.Printf("  API Key: %s", maskString(c.APIKey))
	log.Printf("  Log Level: %s", c.LogLevel)

	return nil
}

// getEnvInt は環境変数を正の整数として取得し、無いか読み取れない場合はデフォルト値を返します
func getEnvInt(key string, defaultValue int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil && n > 0 {
		return n
	}
	return defaultValue
}

// getEnv は環境変数を取得し、存在しない場合はデフォルト値を返します
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// contains はスライスに値が含まれているかチェックします
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// maskString は機密情報をマスクして表示用に変換します
func maskString(s string) string {
	if s == "" {
		return "(not set)"
	}
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "****" + s[len(s)-4:]
}
