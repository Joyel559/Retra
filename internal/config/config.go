package config

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	App    AppConfig    `json:"app"`
	NIM    NIMConfig    `json:"nim"`
	Search SearchConfig `json:"search"`
	Memory MemoryConfig `json:"memory"`
	Log    LogConfig    `json:"log"`
}

type AppConfig struct {
	DefaultSession string `json:"default_session"`
	RequestTimeout int    `json:"request_timeout_sec"`
}

type NIMConfig struct {
	Endpoint    string  `json:"endpoint"`
	APIKey      string  `json:"api_key"`
	Model       string  `json:"model"`
	Temperature float64 `json:"temperature"`
	MaxTokens   int     `json:"max_tokens"`
	Stream      bool    `json:"stream"`
}

type SearchConfig struct {
	MaxResults int `json:"max_results"`
	Workers    int `json:"workers"`
	TimeoutSec int `json:"timeout_sec"`
}

type MemoryConfig struct {
	SQLitePath string `json:"sqlite_path"`
	MaxRecall  int    `json:"max_recall"`
}

type LogConfig struct {
	Level string `json:"level"`
	JSON  bool   `json:"json"`
}

func Default() Config {
	return Config{
		App: AppConfig{DefaultSession: "local", RequestTimeout: 90},
		NIM: NIMConfig{
			Endpoint:    envOr("NIM_ENDPOINT", "http://localhost:8000/v1/chat/completions"),
			APIKey:      os.Getenv("NIM_API_KEY"),
			Model:       envOr("NIM_MODEL", "kimi-k2.6"),
			Temperature: envOrFloat("NIM_TEMPERATURE", 0.0),
			MaxTokens:   envOrInt("NIM_MAX_TOKENS", 1024),
			Stream:      envOrBool("NIM_STREAM", true),
		},
		Search: SearchConfig{MaxResults: 5, Workers: 8, TimeoutSec: 12},
		Memory: MemoryConfig{SQLitePath: "data/memory.db", MaxRecall: 8},
		Log:    LogConfig{Level: "error", JSON: false},
	}
}

func Load(path string) (Config, error) {
	_ = loadDotEnv(".env")
	cfg := Default()
	if path == "" {
		applyEnvOverrides(&cfg)
		return cfg, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, err
	}
	applyEnvOverrides(&cfg)
	if cfg.NIM.Endpoint == "" || cfg.NIM.Model == "" {
		return cfg, errors.New("nim endpoint/model required")
	}
	if cfg.Search.Workers < 1 {
		cfg.Search.Workers = 4
	}
	return cfg, nil
}

func applyEnvOverrides(cfg *Config) {
	cfg.NIM.Endpoint = envOr("NIM_ENDPOINT", cfg.NIM.Endpoint)
	cfg.NIM.APIKey = envOr("NIM_API_KEY", cfg.NIM.APIKey)
	cfg.NIM.Model = envOr("NIM_MODEL", cfg.NIM.Model)
	cfg.NIM.Temperature = envOrFloat("NIM_TEMPERATURE", cfg.NIM.Temperature)
	cfg.NIM.MaxTokens = envOrInt("NIM_MAX_TOKENS", cfg.NIM.MaxTokens)
	cfg.NIM.Stream = envOrBool("NIM_STREAM", cfg.NIM.Stream)
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])
		v = strings.Trim(v, "\"")
		if k == "" {
			continue
		}
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	return s.Err()
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envOrInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		i, err := strconv.Atoi(v)
		if err == nil {
			return i
		}
	}
	return def
}

func envOrFloat(k string, def float64) float64 {
	if v := os.Getenv(k); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err == nil {
			return f
		}
	}
	return def
}

func envOrBool(k string, def bool) bool {
	if v := os.Getenv(k); v != "" {
		b, err := strconv.ParseBool(v)
		if err == nil {
			return b
		}
	}
	return def
}
