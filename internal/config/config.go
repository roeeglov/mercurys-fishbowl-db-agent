// Package config loads the agent's TOML configuration with MFB_* env overrides.
//
// Secrets (MySQL password, agent token) are NOT committed — they live in the
// customer's config.toml or in MFB_* environment variables. The repo ships
// config.example.toml only.
package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/BurntSushi/toml"
)

// Config is the full agent configuration.
type Config struct {
	ListenAddr    string      `toml:"listen_addr"`
	AgentToken    string      `toml:"agent_token"`
	FishbowlRest  RestConfig  `toml:"fishbowl_rest"`
	FishbowlMySQL MySQLConfig `toml:"fishbowl_mysql"`
}

// RestConfig points at the local Fishbowl Advanced REST API.
type RestConfig struct {
	BaseURL string `toml:"base_url"`
}

// MySQLConfig points at the local Fishbowl MySQL server.
type MySQLConfig struct {
	Host                string `toml:"host"`
	Port                int    `toml:"port"`
	User                string `toml:"user"`
	Password            string `toml:"password"`
	Database            string `toml:"database"`
	MaxOpenConns        int    `toml:"max_open_conns"`
	QueryTimeoutSeconds int    `toml:"query_timeout_seconds"`
	MaxRowsPerQuery     int    `toml:"max_rows_per_query"`
}

// Defaults returns the baseline config before file/env are applied.
func Defaults() Config {
	return Config{
		ListenAddr:   "127.0.0.1:7843", // 7842 is used by the existing TS write-back agent; coexist on a separate port
		FishbowlRest: RestConfig{BaseURL: "http://localhost:2456"},
		FishbowlMySQL: MySQLConfig{
			Host:                "localhost",
			Port:                3306,
			Database:            "sandbox",
			MaxOpenConns:        5,
			QueryTimeoutSeconds: 30,
			MaxRowsPerQuery:     5000,
		},
	}
}

// Load reads config from the given TOML path (if present), applies MFB_* env
// overrides, and validates. A missing file is OK if env supplies the secrets.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path != "" {
		if _, err := os.Stat(path); err == nil {
			if _, derr := toml.DecodeFile(path, &cfg); derr != nil {
				return cfg, fmt.Errorf("parse %s: %w", path, derr)
			}
		} else if !os.IsNotExist(err) {
			return cfg, fmt.Errorf("stat %s: %w", path, err)
		}
	}
	applyEnv(&cfg)
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func applyEnv(c *Config) {
	setStr := func(env string, dst *string) {
		if v := os.Getenv(env); v != "" {
			*dst = v
		}
	}
	setInt := func(env string, dst *int) {
		if v := os.Getenv(env); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				*dst = n
			}
		}
	}
	setStr("MFB_LISTEN_ADDR", &c.ListenAddr)
	setStr("MFB_AGENT_TOKEN", &c.AgentToken)
	setStr("MFB_FISHBOWL_REST_BASE_URL", &c.FishbowlRest.BaseURL)
	setStr("MFB_FISHBOWL_MYSQL_HOST", &c.FishbowlMySQL.Host)
	setInt("MFB_FISHBOWL_MYSQL_PORT", &c.FishbowlMySQL.Port)
	setStr("MFB_FISHBOWL_MYSQL_USER", &c.FishbowlMySQL.User)
	setStr("MFB_FISHBOWL_MYSQL_PASSWORD", &c.FishbowlMySQL.Password)
	setStr("MFB_FISHBOWL_MYSQL_DATABASE", &c.FishbowlMySQL.Database)
	setInt("MFB_FISHBOWL_MYSQL_MAX_OPEN_CONNS", &c.FishbowlMySQL.MaxOpenConns)
	setInt("MFB_FISHBOWL_MYSQL_QUERY_TIMEOUT_SECONDS", &c.FishbowlMySQL.QueryTimeoutSeconds)
	setInt("MFB_FISHBOWL_MYSQL_MAX_ROWS_PER_QUERY", &c.FishbowlMySQL.MaxRowsPerQuery)
}

// Validate fails fast on missing/placeholder secrets and bad limits.
func (c Config) Validate() error {
	if c.AgentToken == "" || c.AgentToken == "REPLACE_WITH_256BIT_HEX" {
		return fmt.Errorf("agent_token is not set — put it in config.toml or MFB_AGENT_TOKEN")
	}
	if c.ListenAddr == "" {
		return fmt.Errorf("listen_addr is empty")
	}
	if c.FishbowlRest.BaseURL == "" {
		return fmt.Errorf("fishbowl_rest.base_url is empty")
	}
	if c.FishbowlMySQL.MaxRowsPerQuery <= 0 {
		return fmt.Errorf("fishbowl_mysql.max_rows_per_query must be > 0")
	}
	if c.FishbowlMySQL.QueryTimeoutSeconds <= 0 {
		return fmt.Errorf("fishbowl_mysql.query_timeout_seconds must be > 0")
	}
	if c.FishbowlMySQL.MaxOpenConns <= 0 {
		return fmt.Errorf("fishbowl_mysql.max_open_conns must be > 0")
	}
	return nil
}
