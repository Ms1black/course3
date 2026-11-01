package config

import "testing"

func TestConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/y")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("DB_TIMEOUT", "")
	t.Setenv("SHUTDOWN_TIMEOUT", "")
	t.Setenv("LOCAL_PORT_ONLY", "")
	t.Setenv("OPENAPI_PATH", "")
	c, err := Load()
	if err != nil || c.HTTPAddr != "127.0.0.1:8080" {
		t.Fatalf("unexpected config: %+v %v", c, err)
	}
	t.Setenv("DB_TIMEOUT", "-1s")
	if _, err := Load(); err == nil {
		t.Fatal("accepted negative timeout")
	}
	t.Setenv("DB_TIMEOUT", "2s")
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("accepted missing database")
	}
}

func TestAdapterConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/y")
	t.Setenv("DB_TIMEOUT", "2s")
	t.Setenv("SHUTDOWN_TIMEOUT", "10s")
	t.Setenv("OPENAPI_PATH", "../../contracts/openapi.yaml")
	t.Setenv("LOCAL_PORT_ONLY", "true")
	c, err := Load()
	if err != nil || !c.LocalPortOnly || c.OpenAPIPath != "../../contracts/openapi.yaml" {
		t.Fatalf("adapter config not loaded: %+v %v", c, err)
	}
	t.Setenv("LOCAL_PORT_ONLY", "typo")
	if _, err := Load(); err == nil {
		t.Fatal("accepted invalid access flag")
	}
}
