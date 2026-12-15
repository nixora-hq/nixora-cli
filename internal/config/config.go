package config

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	SchemaVersion  int    `yaml:"schema_version" json:"schema_version"`
	APIURL         string `yaml:"api_url" json:"api_url"`
	OrganizationID string `yaml:"organization_id,omitempty" json:"organization_id,omitempty"`
	WorkloadID     string `yaml:"workload_id,omitempty" json:"workload_id,omitempty"`
	WorkloadName   string `yaml:"workload_name,omitempty" json:"workload_name,omitempty"`
	Type           string `yaml:"type,omitempty" json:"type,omitempty"`
	Environment    string `yaml:"environment,omitempty" json:"environment,omitempty"`
	Provider       string `yaml:"provider,omitempty" json:"provider,omitempty"`
	RuntimeTarget  string `yaml:"runtime_target,omitempty" json:"runtime_target,omitempty"`
}

var DefaultAPIURL = "http://localhost:8000"

func Defaults() Config { return Config{SchemaVersion: 1, APIURL: DefaultAPIURL} }

func UserConfigPath() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "nixora", "config.yaml"), nil
}

func ActiveConfigPath(path string) string {
	if path != "" {
		return path
	}
	if project := findProjectConfig(); project != "" {
		return project
	}
	path, _ = UserConfigPath()
	return path
}

func Load(path string) (Config, error) {
	c := Defaults()
	if path == "" {
		path, _ = UserConfigPath()
		if project := findProjectConfig(); project != "" {
			path = project
		}
	}
	if path != "" {
		b, err := os.ReadFile(path)
		if err == nil {
			if err = yaml.Unmarshal(b, &c); err != nil {
				return c, err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return c, err
		}
	}
	if v := os.Getenv("NIXORA_API_URL"); v != "" {
		c.APIURL = v
	}
	if v := os.Getenv("NIXORA_ORG"); v != "" {
		c.OrganizationID = v
	}
	if c.APIURL == "" {
		c.APIURL = Defaults().APIURL
	}
	if c.SchemaVersion != 1 {
		return c, errors.New("unsupported nixora config schema_version; update the CLI or config file")
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && (strings.EqualFold(u.Hostname(), "localhost") || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
		return c, errors.New("API URL must use HTTPS (HTTP is allowed only for localhost) and cannot include credentials, a query, or a fragment")
	}
	return c, nil
}

func findProjectConfig() string {
	d, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		for _, name := range []string{"nixora.yaml", "nixora.yml", "nixora.json"} {
			p := filepath.Join(d, name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return ""
}

func Save(path string, c Config) error {
	if path == "" {
		var err error
		path, err = UserConfigPath()
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	var b []byte
	var err error
	if filepath.Ext(path) == ".json" {
		b, err = json.MarshalIndent(c, "", "  ")
	} else {
		b, err = yaml.Marshal(c)
	}
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		return err
	}
	return os.Chmod(path, 0600)
}

func ProjectConfigPath(root string) string {
	for _, name := range []string{"nixora.yaml", "nixora.yml", "nixora.json"} {
		p := filepath.Join(root, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(root, "nixora.yaml")
}
