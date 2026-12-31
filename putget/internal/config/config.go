// Package config loads app config.
package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"putget/internal/auth"
	"putget/internal/db"
	"putget/internal/filestore"
	"putget/internal/server"
	"putget/internal/utils/configreader"
	"putget/internal/utils/loqq"
)

const configPrefix = "PUTGET"

// PurgeConfig holds purge settings.
type PurgeConfig struct {
	Age           int64    `json:"age"`
	SelectBuckets []string `json:"selectBuckets"`
	SkipBuckets   []string `json:"skipBuckets"`
}

// ThinningRule holds one thinning rule.
type ThinningRule struct {
	Age           [2]int64 `json:"age"`
	Factor        int      `json:"factor"`
	Daytime       []string `json:"daytime"`
	SelectBuckets []string `json:"selectBuckets"`
	SkipBuckets   []string `json:"skipBuckets"`
}

// ThinningConfig holds thinning rules.
type ThinningConfig struct {
	Rules []ThinningRule `json:"rules"`
}

// MaintenanceConfig holds maintenance settings.
type MaintenanceConfig struct {
	Purge    PurgeConfig    `json:"purge"`
	Thinning ThinningConfig `json:"thinning"`
}

// Config holds app settings.
type Config struct {
	Server      server.Config
	Auth        auth.Config
	DB          db.Config
	FileStore   filestore.Config
	Log         loqq.Config
	Maintenance MaintenanceConfig
	ShowConfig  bool
}

// Load reads config from defaults, JSON, env and flags.
func Load(extraFlags ...func(fs *flag.FlagSet)) *Config {
	cfg := &Config{}
	jsonPath := os.Getenv(configPrefix + "_CONFIG_JSON")
	jsonEnKey := os.Getenv(configPrefix + "_CONFIG_ENKEY")
	var applyCustomFlags func(fs *flag.FlagSet)
	if extraFlags != nil {
		applyCustomFlags = extraFlags[0]
	}
	err := configreader.ReadConfig(
		cfg,
		configPrefix,
		os.Args[1:],
		jsonPath,
		jsonEnKey,
		applyCustomFlags,
	)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "error loading config: %v\n", err)
		os.Exit(1)
	}
	if err := cfg.Auth.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "invalid auth config: %v\n", err)
		os.Exit(1)
	}
	if cfg.ShowConfig {
		jcfg, _ := json.Marshal(cfg)
		fmt.Println(string(jcfg))
		os.Exit(0)
	}
	return cfg
}
