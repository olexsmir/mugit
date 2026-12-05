package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrConfigNotFound = errors.New("no config file found")
	ErrUnsetEnv       = errors.New("environment variable is not set")
	ErrFileNotFound   = errors.New("provided file path is invalid")
)

type Config struct {
	Bind string `c:"bind"`
	Port int    `c:"port"`
	Dir  string `c:"dir"`

	Host         string   `c:"host"`
	Title        string   `c:"title"`
	Description  string   `c:"description"`
	Modt         string   `c:"modt"`
	Readmes      []string `c:"readmes,rep"`
	FeedsEnabled bool     `c:"feeds,true"`

	SSHEnabled bool     `c:"ssh"`
	SSHUser    string   `c:"ssh-user"`
	SSHKeys    []string `c:"ssh-key,rep"`
	SSHLogFile string   `c:"ssh-log-file"`

	MirrorEnabled     bool          `c:"mirror"`
	MirrorInterval    time.Duration `c:"mirror-interval"`
	MirrorGithubToken string        `c:"mirror-github-token"`

	CacheHomepage time.Duration `c:"cache-homepage"`
	CacheReadme   time.Duration `c:"cache-readme"`
	CacheDiff     time.Duration `c:"cache-diff"`
}

func Load(fpath string) (*Config, error) {
	configBytes, err := os.ReadFile(fpath)
	if err != nil {
		return nil, err
	}

	var config Config
	if cerr := unmarshal(configBytes, &config); cerr != nil {
		return nil, fmt.Errorf("parsing config: %w", cerr)
	}

	if config.Dir, err = filepath.Abs(config.Dir); err != nil {
		return nil, err
	}

	config.ensureDefaults()

	if perr := config.parseValues(); perr != nil {
		return nil, perr
	}

	if verr := config.validate(); verr != nil {
		return nil, verr
	}

	return &config, nil
}

// PathOrDefault uses userPath, if it's "", or invalid path, will default to one of those(in priority order)
// 1. ./config.yaml
// 2. /etc/mugit.yaml
// 3. /var/lib/mugit/config.yaml
func PathOrDefault(userPath string) string {
	return pathOrDefaultWithCandidates(userPath, []string{
		"./config",
		"/etc/mugit",
		"/var/lib/mugit/config",
	})
}

func pathOrDefaultWithCandidates(path string, candidates []string) string {
	if isFileExists(path) {
		return path
	}

	for _, fpath := range candidates {
		if isFileExists(fpath) {
			return fpath
		}
	}

	return ""
}

func (c *Config) ensureDefaults() {
	// http
	if c.Port == 0 {
		c.Port = 8080
	}

	// meta
	if c.Title == "" {
		c.Title = "my mugit"
	}

	// repos
	if len(c.Readmes) == 0 {
		c.Readmes = []string{
			"README.md", "readme.md",
			"README.html", "readme.html",
			"README.txt", "readme.txt",
			"readme",
		}
	}

	// ssh
	if c.SSHUser == "" {
		c.SSHUser = "git"
	}
	if c.SSHLogFile == "" {
		c.SSHLogFile = filepath.Join(c.Dir, "mugit-ssh.log")
	}

	// mirroring
	if c.MirrorInterval == 0 {
		c.MirrorInterval = 8 * time.Hour
	}

	// cache
	if c.CacheHomepage == 0 {
		c.CacheHomepage = 5 * time.Minute
	}

	if c.CacheReadme == 0 {
		c.CacheReadme = 1 * time.Minute
	}

	if c.CacheDiff == 0 {
		c.CacheDiff = 15 * time.Minute
	}
}

func (c *Config) parseValues() error {
	if c.MirrorEnabled {
		ghToken, err := parseValue(c.MirrorGithubToken)
		if err != nil {
			return err
		}
		c.MirrorGithubToken = ghToken
	}
	return nil
}

func parseValue(value string) (string, error) {
	envPrefix := "$env:"
	filePrefix := "$file:"

	switch {
	case strings.HasPrefix(value, envPrefix):
		env := os.Getenv(os.ExpandEnv(value[len(envPrefix):]))
		if env == "" {
			return "", ErrUnsetEnv
		}
		return env, nil

	case strings.HasPrefix(value, filePrefix):
		// supports only absolute paths

		fpath := value[len(filePrefix):]
		if !isFileExists(fpath) {
			return "", ErrFileNotFound
		}

		data, err := os.ReadFile(fpath)
		if err != nil {
			return "", err
		}

		return strings.TrimSpace(string(data)), nil

	default:
		return value, nil
	}
}

func isFileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func isDirExists(path string) bool {
	i, err := os.Stat(path)
	if err != nil {
		return false
	}
	return i.IsDir()
}
