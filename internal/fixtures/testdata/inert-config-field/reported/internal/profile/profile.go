// Package profile reads files in YAML.
package profile

import (
	"bytes"
	"os"

	"gopkg.in/yaml.v3"
)

// Profile is a format of the relay: it writes the first one itself.
type Profile struct {
	Name string `yaml:"name"`
	// Shell only gets a default.
	Shell string `yaml:"shell"`
	// Created is a record for people.
	Created string `yaml:"created"`
	// Folder goes to a field that nobody reads.
	Folder string `yaml:"folder"`
}

type session struct {
	name   string
	folder string
}

// Load reads a profile, and writes one if there is none.
func Load(path string) (*Profile, error) {
	p := &Profile{Name: "relay", Shell: "sh", Created: os.Getenv("NOW")}
	data, err := os.ReadFile(path)
	if err != nil {
		if data, err = yaml.Marshal(p); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return nil, err
		}
	}
	if err := yaml.Unmarshal(data, p); err != nil {
		return nil, err
	}
	s := session{name: p.Name, folder: p.Folder}
	if again, err := repeat(data); err == nil {
		data = again
	}
	p.Name = s.name + open(data)
	return p, nil
}

// manifest belongs to a program that the relay starts. Nothing here says otherwise.
type manifest struct {
	Command   string `yaml:"command"`
	Publisher string `yaml:"publisher"`
}

// peerConfig is written by hand for another program, so that the relay only checks it.
type peerConfig struct {
	Address string `yaml:"address"`
	Token   string `yaml:"token_variable"`
	Region  string `yaml:"region"`
}

// hostConfig is a file of the host. Its other fields are tolerated, but not checked.
type hostConfig struct {
	Port int `yaml:"port"`
	Rack int `yaml:"rack"`
}

// rules are read by a decoder that refuses unknown keys, which makes the format one of the relay.
type rules struct {
	Deny  []string `yaml:"deny"`
	Allow []string `yaml:"allow"`
}

// badge is written again by the relay.
type badge struct {
	Text  string `yaml:"text"`
	Color string `yaml:"color"`
}

func repeat(data []byte) ([]byte, error) {
	var b badge
	if err := yaml.Unmarshal(data, &b); err != nil || b.Text == "" {
		return nil, err
	}
	return yaml.Marshal(b)
}

// decode hands its argument on to the library.
func decode(data []byte, v any) error { return yaml.Unmarshal(data, v) }

func open(data []byte) string {
	var m manifest
	var c peerConfig
	var h hostConfig
	if yaml.Unmarshal(data, &m) != nil || decode(data, &c) != nil || yaml.Unmarshal(data, &h) != nil {
		return ""
	}
	var r rules
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if d.Decode(&r) != nil || h.Port == 0 || len(r.Deny) > 0 {
		return ""
	}
	if c.Address == "" {
		return "address: %s\ntoken_variable: %s\n"
	}
	return m.Command
}
