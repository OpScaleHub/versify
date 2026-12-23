// Package config loads optional .versify.yaml configuration. The parser
// intentionally supports a small, strict YAML subset so Versify has no external
// dependencies and typos fail loudly instead of being silently ignored.
package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/OpScaleHub/versify/internal/conventional"
	"github.com/OpScaleHub/versify/internal/semver"
)

// FileName is the default configuration file looked up in the repository root.
const FileName = ".versify.yaml"

// Config holds all configurable behavior. Command-line flags override values
// loaded from the configuration file.
type Config struct {
	Prefix         string
	InitialVersion string
	Path           string
	AddSuffix      bool
	SuffixFormat   string
	Prerelease     string
	BuildMetadata  string
	Types          map[string]semver.Bump
	Ignore         []*regexp.Regexp
}

// Default returns the built-in zero-configuration defaults.
func Default() Config {
	defaults := conventional.DefaultConfig()
	return Config{
		Prefix:         "v",
		InitialVersion: "0.0.0",
		SuffixFormat:   "short-hash",
		Types:          defaults.Types,
		Ignore:         defaults.Ignore,
	}
}

// Load reads path when given, or auto-discovers FileName in dir.
// When auto-discovering and no config file exists, Default is returned.
func Load(path, dir string) (Config, error) {
	if path == "" {
		candidate := filepath.Join(dir, FileName)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return Default(), nil
		}
		path = candidate
	}

	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	defer f.Close()

	cfg, err := Parse(f)
	if err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, nil
}

// Parse parses the supported YAML subset from r on top of Default.
func Parse(r io.Reader) (Config, error) {
	cfg := Default()
	cfg.Types = make(map[string]semver.Bump, len(cfg.Types))
	for k, v := range Default().Types {
		cfg.Types[k] = v
	}

	scanner := bufio.NewScanner(r)
	lineNo := 0
	section := ""
	sectionIndent := -1
	for scanner.Scan() {
		lineNo++
		line, err := stripComment(scanner.Text())
		if err != nil {
			return Config{}, fmt.Errorf("line %d: %w", lineNo, err)
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		text := strings.TrimSpace(line)

		if indent == 0 {
			section = ""
			key, value, ok := splitKeyValue(text)
			if !ok {
				return Config{}, fmt.Errorf("line %d: expected 'key: value'", lineNo)
			}
			switch key {
			case "prefix", "initial-version", "path", "suffix-format", "prerelease", "build-metadata", "add-suffix":
				if err := setScalar(&cfg, key, value); err != nil {
					return Config{}, fmt.Errorf("line %d: %w", lineNo, err)
				}
			case "types", "ignore":
				if value != "" {
					return Config{}, fmt.Errorf("line %d: %q must be a block, not a scalar", lineNo, key)
				}
				section = key
				sectionIndent = 0
			default:
				return Config{}, fmt.Errorf("line %d: unknown key %q", lineNo, key)
			}
			continue
		}

		if section == "" || indent <= sectionIndent {
			return Config{}, fmt.Errorf("line %d: unexpected indented line %q", lineNo, text)
		}
		switch section {
		case "types":
			key, value, ok := splitKeyValue(text)
			if !ok || key == "" || value == "" {
				return Config{}, fmt.Errorf("line %d: expected 'type: bump'", lineNo)
			}
			if !validTypeName(key) {
				return Config{}, fmt.Errorf("line %d: invalid commit type %q", lineNo, key)
			}
			bump, err := semver.ParseBump(value)
			if err != nil {
				return Config{}, fmt.Errorf("line %d: %w", lineNo, err)
			}
			cfg.Types[key] = bump
		case "ignore":
			if !strings.HasPrefix(text, "-") {
				return Config{}, fmt.Errorf("line %d: expected '- <regex>'", lineNo)
			}
			pattern, err := unquote(strings.TrimSpace(strings.TrimPrefix(text, "-")))
			if err != nil {
				return Config{}, fmt.Errorf("line %d: %w", lineNo, err)
			}
			re, err := regexp.Compile(pattern)
			if err != nil {
				return Config{}, fmt.Errorf("line %d: invalid ignore regex %q: %w", lineNo, pattern, err)
			}
			cfg.Ignore = append(cfg.Ignore, re)
		}
	}
	if err := scanner.Err(); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks semantic constraints on a Config.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Prefix) == "" {
		return fmt.Errorf("prefix must not be empty")
	}
	if _, err := semver.Parse(c.InitialVersion); err != nil {
		return fmt.Errorf("invalid initial-version %q: %w", c.InitialVersion, err)
	}
	if c.SuffixFormat != "short-hash" && c.SuffixFormat != "datetime" {
		return fmt.Errorf("invalid suffix-format %q (expected short-hash or datetime)", c.SuffixFormat)
	}
	if c.Prerelease != "" && !semver.ValidPrerelease(c.Prerelease) {
		return fmt.Errorf("invalid prerelease %q", c.Prerelease)
	}
	if c.BuildMetadata != "" && !semver.ValidBuild(c.BuildMetadata) {
		return fmt.Errorf("invalid build-metadata %q", c.BuildMetadata)
	}
	return nil
}

func setScalar(cfg *Config, key, value string) error {
	v, err := unquote(value)
	if err != nil {
		return err
	}
	switch key {
	case "prefix":
		cfg.Prefix = v
	case "initial-version":
		cfg.InitialVersion = v
	case "path":
		cfg.Path = v
	case "suffix-format":
		cfg.SuffixFormat = v
	case "prerelease":
		cfg.Prerelease = v
	case "build-metadata":
		cfg.BuildMetadata = v
	case "add-suffix":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid boolean %q for add-suffix", v)
		}
		cfg.AddSuffix = b
	}
	return nil
}

func splitKeyValue(line string) (string, string, bool) {
	idx := strings.IndexByte(line, ':')
	if idx < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:]), true
}

func validTypeName(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

// stripComment removes an unquoted # comment and returns the trimmed line.
func stripComment(line string) (string, error) {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == '\\' && quote == '"' && i+1 < len(line) {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '#':
			if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
				return line[:i], nil
			}
		}
	}
	if quote != 0 {
		return "", fmt.Errorf("unterminated quote")
	}
	return line, nil
}

func unquote(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	if s[0] == '"' {
		v, err := strconv.Unquote(s)
		if err != nil {
			return "", fmt.Errorf("invalid quoted string %q: %w", s, err)
		}
		return v, nil
	}
	if s[0] == '\'' {
		if len(s) < 2 || s[len(s)-1] != '\'' {
			return "", fmt.Errorf("unterminated single-quoted string %q", s)
		}
		return s[1 : len(s)-1], nil
	}
	return s, nil
}
