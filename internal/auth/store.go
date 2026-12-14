package auth

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/zalando/go-keyring"
)

const service = "nixora-cli"

type Credentials struct {
	AccessToken string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	DeviceID string `json:"device_id"`
	DeviceToken string `json:"device_token"`
	OrganizationID string `json:"organization_id,omitempty"`
	UserID string `json:"user_id,omitempty"`
}

func Get() (Credentials, error) {
	if raw := os.Getenv("NIXORA_ACCESS_TOKEN"); raw != "" { return Credentials{AccessToken: raw, RefreshToken: os.Getenv("NIXORA_REFRESH_TOKEN"), OrganizationID: os.Getenv("NIXORA_ORG")}, nil }
	b, err := keyring.Get(service, "session")
	if err != nil { return Credentials{}, err }
	var c Credentials
	err = json.Unmarshal([]byte(b), &c)
	return c, err
}

func Put(c Credentials, sessionOnly bool) error {
	if sessionOnly { return errors.New("session-only mode cannot persist credentials; set NIXORA_ACCESS_TOKEN for this shell session") }
	b, err := json.Marshal(c); if err != nil { return err }
	return keyring.Set(service, "session", string(b))
}

func Clear() error { err := keyring.Delete(service, "session"); if errors.Is(err, keyring.ErrNotFound) { return nil }; return err }
