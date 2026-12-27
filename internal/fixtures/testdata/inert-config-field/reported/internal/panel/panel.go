// Package panel shows the relay in a browser.
package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

// Config is the content of panel.json.
type Config struct {
	Title string `json:"title"`
	// Description is for whoever opens the file.
	Description string `json:"description"`

	// PageSize gets a default, which goes into a new file. The pages are as long as they like.
	PageSize int `json:"page_size"`
}

// Load reads the file, and writes one if there is none.
func Load(path string) (*Config, error) {
	c := &Config{Title: "relay", PageSize: 20}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, save(path, c)
	}
	if err != nil {
		return nil, err
	}
	return c, json.Unmarshal(data, c)
}

func save(path string, c *Config) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

type key struct{}

// With hands the configuration on, which reads nothing in it.
func With(ctx context.Context, c *Config) context.Context { return context.WithValue(ctx, key{}, c) }

// Page is something to look at.
type Page interface {
	Show(ctx context.Context) string
}

type front struct{ config *Config }

func (f *front) Show(ctx context.Context) string {
	if c, ok := ctx.Value(key{}).(*Config); ok {
		return c.Title
	}
	return f.config.Title
}

type empty struct{}

func (empty) Show(context.Context) string { return "" }

// Pages lists what there is. A page that is printed shows none of its settings.
func Pages(c *Config) []Page {
	pages := []Page{&front{c}, empty{}}
	for _, p := range pages {
		fmt.Printf("%T\n", p)
	}
	return pages
}
