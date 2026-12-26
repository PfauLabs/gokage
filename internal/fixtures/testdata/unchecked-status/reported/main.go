// Command fetch loads an archive and the name of the latest release. download saves whatever comes,
// latest cannot tell a page that says 404 from an answer. The others look at the status, or at what
// they have decoded.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
)

const host = "https://example.com"

type release struct {
	TagName string `json:"tag_name"`
	Size    int    `json:"size"`
}

func main() {
	fmt.Println(download("a.zip"), save("b.zip"))
	fmt.Println(latest())
	fmt.Println(checked())
	fmt.Println(looked())
}

func download(path string) error {
	resp, err := http.Get(host + "/archive")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		return errors.Join(err, f.Close())
	}
	return f.Close()
}

func save(path string) error {
	resp, err := get("/archive")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func latest() (*release, error) {
	resp, err := http.Get(host + "/latest")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

func checked() (*release, error) {
	resp, err := http.Get(host + "/latest")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	var r release
	err = json.NewDecoder(resp.Body).Decode(&r)
	return &r, err
}

func looked() (string, error) {
	resp, err := http.Get(host + "/latest")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var r release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", err
	}
	if r.TagName == "" {
		return "", errors.New("no release")
	}
	return r.TagName, nil
}

// get turns a bad status into an error.
func get(path string) (*http.Response, error) {
	resp, err := http.Get(host + path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, errors.Join(errors.New(resp.Status), resp.Body.Close())
	}
	return resp, nil
}
