package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type Config struct {
	GigaKey, GigaScope, GigaModel        string
	HTTPAddr, DatabaseURL                string
	DBTimeout, ShutdownTimeout           time.Duration
	OpenAPIPath                          string
	LocalPortOnly                        bool
	FilesDir, WebOrigin, TLSCert, TLSKey string
	MaxUploadBytes                       int64
	SessionTTL, RequestTimeout           time.Duration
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
	c.FilesDir = os.Getenv("FILES_DIR")
	if c.FilesDir == "" {
		c.FilesDir = "data/documents"
	}
	var err error
	c.FilesDir, err = filepath.Abs(c.FilesDir)
	if err != nil {
		return c, fmt.Errorf("invalid FILES_DIR")
	}
	c.WebOrigin = os.Getenv("WEB_ORIGIN")
	if c.WebOrigin == "" {
		c.WebOrigin = "https://localhost:8443"
	}
	origin, e := url.Parse(c.WebOrigin)
	if e != nil || origin.Scheme != "https" || origin.Host == "" || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" || origin.User != nil {
		return c, fmt.Errorf("WEB_ORIGIN must be an HTTPS origin")
	}
	c.TLSCert = os.Getenv("TLS_CERT_FILE")
	c.TLSKey = os.Getenv("TLS_KEY_FILE")
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return c, fmt.Errorf("TLS certificate and key must be configured together")
	}
	c.MaxUploadBytes = 10 << 20
	if v := os.Getenv("MAX_UPLOAD_BYTES"); v != "" {
		c.MaxUploadBytes, e = strconv.ParseInt(v, 10, 64)
		if e != nil || c.MaxUploadBytes < 1 || c.MaxUploadBytes > 50<<20 {
			return c, fmt.Errorf("MAX_UPLOAD_BYTES must be 1..52428800")
		}
	}
	c.RequestTimeout = 15 * time.Second
	if v := os.Getenv("REQUEST_TIMEOUT"); v != "" {
		c.RequestTimeout, e = time.ParseDuration(v)
		if e != nil || c.RequestTimeout < time.Second || c.RequestTimeout > time.Minute {
			return c, fmt.Errorf("REQUEST_TIMEOUT must be 1s..1m")
		}
	}
	c.SessionTTL = 24 * time.Hour
	if v := os.Getenv("SESSION_TTL"); v != "" {
		c.SessionTTL, e = time.ParseDuration(v)
		if e != nil || c.SessionTTL < time.Minute || c.SessionTTL > 30*24*time.Hour {
			return c, fmt.Errorf("SESSION_TTL must be 1m..720h")
		}
	}
	c.GigaKey = os.Getenv("GIGACHAT_AUTH_KEY")
	c.GigaScope = os.Getenv("GIGACHAT_SCOPE")
	c.GigaModel = os.Getenv("GIGACHAT_MODEL")
	if c.GigaScope == "" {
		c.GigaScope = "GIGACHAT_API_PERS"
	}
	switch c.GigaScope {
	case "GIGACHAT_API_PERS", "GIGACHAT_API_B2B", "GIGACHAT_API_CORP":
	default:
		return c, fmt.Errorf("invalid GIGACHAT_SCOPE")
	}
	if c.GigaModel == "" {
		c.GigaModel = "GigaChat-2"
	}
	return c, nil
}
