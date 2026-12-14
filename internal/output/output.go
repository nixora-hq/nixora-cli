package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// StructuredOutput (02.05): no colour, no banners — safe to copy and parse.

// The gateway address is scrubbed from structured output too.

func JSON(v any) error {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false) // keep log text such as "> pnpm build" readable
	e.SetIndent("", "  ")
	if err := e.Encode(v); err != nil {
		return err
	}
	_, err := os.Stdout.WriteString(Scrub(b.String()))
	return err
}

func YAML(v any) error {
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	if err := e.Encode(v); err != nil {
		return err
	}
	if err := e.Close(); err != nil {
		return err
	}
	_, err := os.Stdout.WriteString(Scrub(b.String()))
	return err
}

func Human(v any) { fmt.Println(Scrub(strings.TrimSpace(fmt.Sprint(v)))) }
