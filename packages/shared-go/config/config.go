// Package config loads environment configuration with sane defaults and
// fast-fail validation. Every service should call MustLoad at startup.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv  string
	AppPort int

	PublicAPIURL string
	PublicWebURL string

	DatabaseURL string
	RedisURL    string

	// MetricsToken guards /metrics when set. Scrapers present it as a bearer
	// token. Empty leaves the endpoint open, which is only safe when it is not
	// reachable from the internet.
	MetricsToken string

	JWT     JWTConfig
	OAuth   OAuthConfig
	AI      AIConfig
	Billing BillingConfig
}

type JWTConfig struct {
	PrivateKeyPath string
	PublicKeyPath  string
	Issuer         string
	AccessTTL      time.Duration
	RefreshTTL     time.Duration
}

type OAuthProviderConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

type OAuthConfig struct {
	StateSecret string
	Google      OAuthProviderConfig
	GitHub      OAuthProviderConfig
	LinkedIn    OAuthProviderConfig
}

type AIConfig struct {
	OpenAIKey      string
	AnthropicKey   string
	ResumeProv     string
	LinkedInProv   string
	InterviewProv  string
	AnthropicModel string
	OpenAIModel    string
}

type BillingConfig struct {
	StripeSecret        string
	StripeWebhookSecret string
	StripePricePro      string
	StripePricePremium  string
	MpesaConsumerKey    string
	MpesaConsumerSecret string
	MpesaShortcode      string
	MpesaPasskey        string
	MpesaCallbackURL    string
}

func MustLoad() *Config {
	c, err := Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(2)
	}
	return c
}

func Load() (*Config, error) {
	c := &Config{
		AppEnv:       getEnv("APP_ENV", "development"),
		AppPort:      getEnvInt("APP_PORT", 8080),
		PublicAPIURL: getEnv("PUBLIC_API_URL", "http://localhost:8080"),
		PublicWebURL: getEnv("PUBLIC_WEB_URL", "http://localhost:3000"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		RedisURL:     os.Getenv("REDIS_URL"),
		MetricsToken: os.Getenv("METRICS_TOKEN"),
		JWT: JWTConfig{
			PrivateKeyPath: os.Getenv("JWT_PRIVATE_KEY_PATH"),
			PublicKeyPath:  os.Getenv("JWT_PUBLIC_KEY_PATH"),
			Issuer:         getEnv("JWT_ISSUER", "lumara.ai"),
			AccessTTL:      getEnvDuration("JWT_ACCESS_TTL", 15*time.Minute),
			RefreshTTL:     getEnvDuration("JWT_REFRESH_TTL", 720*time.Hour),
		},
		OAuth: OAuthConfig{
			StateSecret: os.Getenv("OAUTH_STATE_SECRET"),
			Google: OAuthProviderConfig{
				ClientID:     os.Getenv("GOOGLE_OAUTH_CLIENT_ID"),
				ClientSecret: os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"),
				RedirectURL:  os.Getenv("GOOGLE_OAUTH_REDIRECT_URL"),
			},
			GitHub: OAuthProviderConfig{
				ClientID:     os.Getenv("GITHUB_OAUTH_CLIENT_ID"),
				ClientSecret: os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"),
				RedirectURL:  os.Getenv("GITHUB_OAUTH_REDIRECT_URL"),
			},
			LinkedIn: OAuthProviderConfig{
				ClientID:     os.Getenv("LINKEDIN_OAUTH_CLIENT_ID"),
				ClientSecret: os.Getenv("LINKEDIN_OAUTH_CLIENT_SECRET"),
				RedirectURL:  os.Getenv("LINKEDIN_OAUTH_REDIRECT_URL"),
			},
		},
		AI: AIConfig{
			OpenAIKey:      os.Getenv("OPENAI_API_KEY"),
			AnthropicKey:   os.Getenv("ANTHROPIC_API_KEY"),
			ResumeProv:     getEnv("RESUME_PROVIDER", "anthropic"),
			LinkedInProv:   getEnv("LINKEDIN_PROVIDER", "anthropic"),
			InterviewProv:  getEnv("INTERVIEW_PROVIDER", "anthropic"),
			AnthropicModel: getEnv("ANTHROPIC_MODEL", "claude-opus-4-7"),
			OpenAIModel:    getEnv("OPENAI_MODEL", "gpt-4o"),
		},
		Billing: BillingConfig{
			StripeSecret:        os.Getenv("STRIPE_SECRET_KEY"),
			StripeWebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"),
			StripePricePro:      os.Getenv("STRIPE_PRICE_PRO"),
			StripePricePremium:  os.Getenv("STRIPE_PRICE_PREMIUM"),
			MpesaConsumerKey:    os.Getenv("MPESA_CONSUMER_KEY"),
			MpesaConsumerSecret: os.Getenv("MPESA_CONSUMER_SECRET"),
			MpesaShortcode:      os.Getenv("MPESA_SHORTCODE"),
			MpesaPasskey:        os.Getenv("MPESA_PASSKEY"),
			MpesaCallbackURL:    os.Getenv("MPESA_CALLBACK_URL"),
		},
	}

	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) validate() error {
	var missing []string
	if c.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if c.RedisURL == "" {
		missing = append(missing, "REDIS_URL")
	}
	if c.AppEnv == "production" {
		if c.OAuth.StateSecret == "" || len(c.OAuth.StateSecret) < 32 {
			missing = append(missing, "OAUTH_STATE_SECRET (>=32 bytes)")
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required env: %s", strings.Join(missing, ", "))
	}
	return nil
}

func (c *Config) IsProd() bool { return c.AppEnv == "production" }

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getEnvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
