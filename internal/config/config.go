package config

import (
	"github.com/spf13/viper"
	"time"
)

type Config struct {
	Addr           string
	Env            string
	DatabaseURL    string
	StorageRoot    string
	MaxUploadBytes int64
	AccessTokenTTL time.Duration
}

func Load() Config {
	viper.SetDefault("APP_ADDR", ":8080")
	viper.SetDefault("APP_ENV", "development")
	viper.SetDefault("DATABASE_URL", "")
	viper.SetDefault("STORAGE_ROOT", "./var/attachments")
	viper.SetDefault("MAX_UPLOAD_BYTES", 10<<20)
	viper.SetDefault("ACCESS_TOKEN_TTL", "15m")
	viper.AutomaticEnv()
	ttl, _ := time.ParseDuration(viper.GetString("ACCESS_TOKEN_TTL"))
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	return Config{Addr: viper.GetString("APP_ADDR"), Env: viper.GetString("APP_ENV"), DatabaseURL: viper.GetString("DATABASE_URL"), StorageRoot: viper.GetString("STORAGE_ROOT"), MaxUploadBytes: int64(viper.GetInt("MAX_UPLOAD_BYTES")), AccessTokenTTL: ttl}
}
