package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr, DatabaseURL      string
	DBTimeout, ShutdownTimeout time.Duration
	OpenAPIPath                string
	LocalPortOnly              bool
}

func Load() (Config, error) {
	c := Config{HTTPAddr: os.Getenv("HTTP_ADDR"), DatabaseURL: os.Getenv("DATABASE_URL")}
	if c.HTTPAddr == "" {
		c.HTTPAddr = "127.0.0.1:8080"
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	c.OpenAPIPath = os.Getenv("OPENAPI_PATH")
	if c.OpenAPIPath == "" {
		c.OpenAPIPath = "contracts/openapi.yaml"
	}
	if value := os.Getenv("LOCAL_PORT_ONLY"); value != "" {
		var err error
		c.LocalPortOnly, err = strconv.ParseBool(value)
		if err != nil {
			return c, fmt.Errorf("LOCAL_PORT_ONLY must be a boolean")
		}
	}
	for key, target := range map[string]*time.Duration{"DB_TIMEOUT": &c.DBTimeout, "SHUTDOWN_TIMEOUT": &c.ShutdownTimeout} {
		value := os.Getenv(key)
		if value == "" {
			if key == "DB_TIMEOUT" {
				value = "2s"
			} else {
				value = "10s"
			}
		}
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 || d > time.Minute {
			return c, fmt.Errorf("%s must be a positive duration up to 1m", key)
		}
		*target = d
	}
	return c, nil
}
