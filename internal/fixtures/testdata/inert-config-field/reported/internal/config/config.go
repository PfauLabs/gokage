// Package config reads the settings of the relay.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Config is the content of relay.json.
type Config struct {
	// Schema helps editors.
	Schema string `json:"$schema"`

	Host string `json:"host"`
	Port int    `json:"port"`

	// Retries gets a default and is never looked at.
	Retries int `json:"retries"`

	// Tags is filled and extended. Nobody asks what is in it.
	Tags []string `json:"tags,omitempty"`

	// Limits is read by main, and one of its fields is, too.
	Limits Limits `json:"limits"`

	// TLS is compared with nil only.
	TLS *TLS `json:"tls"`

	Log struct {
		Level string `json:"level"`
		File  string `json:"file"`
	} `json:"log"`

	// Backup is never read. That covers the fields of its type.
	Backup Backup `json:"backup"`

	// Note is left out of the file.
	Note string `json:"-"`

	// cache is no setting.
	cache map[string]string
}

// Limits slow the relay down.
type Limits struct {
	Rate  int `json:"rate"`
	Burst int `json:"burst"`
}

// TLS names two files.
type TLS struct {
	Cert string `json:"cert"`
	Key  string `json:"key"`
}

// Backup says where to put copies.
type Backup struct {
	Dir  string `json:"dir"`
	Keep int    `json:"keep"`
}

// Load reads and checks the file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{Retries: 3, cache: map[string]string{}, Note: path}
	if err := json.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.Tags = append(c.Tags, "relay")
	c.Log.File = strings.TrimSpace(c.Log.File)
	if c.Log.Level == "" {
		c.Log.Level = "info"
	}
	return c, nil
}

// Addr is where to listen.
func (c *Config) Addr() string {
	if c.TLS != nil && (c.TLS.Cert == "" || c.TLS.Key == "") {
		return ""
	}
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}
