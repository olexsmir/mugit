package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"olexsmir.xyz/x/is"
)

func TestConfig_parseValue(t *testing.T) {
	def := "qwerty123"

	t.Run("string", func(t *testing.T) {
		r, err := parseValue(def)
		is.Err(t, err, nil)
		is.Equal(t, r, def)
	})

	t.Run("env var", func(t *testing.T) {
		t.Setenv("secret_value", "123")
		r, err := parseValue("$env:secret_value")
		is.Err(t, err, nil)
		is.Equal(t, r, "123")
	})

	t.Run("unset env var", func(t *testing.T) {
		_, err := parseValue("$env:secret_password")
		is.Err(t, err, ErrUnsetEnv)
	})

	t.Run("file", func(t *testing.T) {
		fpath, _ := filepath.Abs("./testdata/file_value")
		r, err := parseValue("$file:" + fpath)
		is.Err(t, err, nil)
		is.Equal(t, r, def)
	})

	t.Run("non existing file", func(t *testing.T) {
		_, err := parseValue("$file:/not/exists")
		is.Err(t, err, ErrFileNotFound)
	})

	t.Run("file, not set path", func(t *testing.T) {
		_, err := parseValue("$file:")
		is.Err(t, err, ErrFileNotFound)
	})
}

func TestPathOrDefaultWithCandidates(t *testing.T) {
	first := candidateFile(t, "first.yaml")
	second := candidateFile(t, "second.yaml")
	third := candidateFile(t, "third.yaml")

	t.Run("returns user path when exists", func(t *testing.T) {
		userPath := candidateFile(t, "user.yaml")
		candidates := []string{first, second, third}
		got := pathOrDefaultWithCandidates(userPath, candidates)
		if got != userPath {
			t.Errorf("got %q, want %q", got, userPath)
		}
	})

	t.Run("returns first existing candidate", func(t *testing.T) {
		candidates := []string{first, second, third}
		got := pathOrDefaultWithCandidates("", candidates)
		is.Equal(t, got, first)
	})

	t.Run("returns empty when nothing exists", func(t *testing.T) {
		candidates := []string{}
		got := pathOrDefaultWithCandidates("", candidates)
		if got != "" {
			t.Errorf("got %q, want empty", got)
		}
	})
}

func candidateFile(t *testing.T, name string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	_ = os.WriteFile(out, []byte("test"), 0o644)
	return out
}

func TestConfig_Testdata(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "test_config"))
	is.Err(t, err, nil)

	var got Config
	err = unmarshal(data, &got)
	is.Err(t, err, nil)

	want := Config{
		Host:              "git.olexsmir.xyz",
		Dir:               "/var/lib/mugit/",
		Port:              8008,
		Title:             "my little git server",
		Description:       "hey kid, come get your free software",
		Modt:              "Welcome to 🐮 mugit!",
		Readmes:           []string{"readme", "readme.txt", "README.md"},
		FeedsEnabled:      true,
		SSHEnabled:        true,
		SSHUser:           "git",
		SSHKeys:           []string{"key1", "key2"},
		MirrorEnabled:     true,
		MirrorInterval:    5 * time.Hour,
		MirrorGithubToken: "very-sercret-token",
		CacheHomepage:     10 * time.Minute,
		CacheReadme:       1 * time.Minute,
		CacheDiff:         15 * time.Minute,
	}
	is.Equal(t, want, got)
}

func TestLoad(t *testing.T) {
	t.Setenv("MUGIT_TEST_TOKEN", "secret-token")

	repoDir := t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "mugit.conf")
	content := "" +
		"host = git.example.com\n" +
		"dir = " + repoDir + "\n" +
		"ssh = true\n" +
		"ssh-key = key1\n" +
		"ssh-key = key2,key3\n" +
		"mirror = true\n" +
		"mirror-github-token = $env:MUGIT_TEST_TOKEN\n"

	err := os.WriteFile(cfgPath, []byte(content), 0o600)
	is.Err(t, err, nil)

	cfg, err := Load(cfgPath)
	is.Err(t, err, nil)

	is.Equal(t, "git.example.com", cfg.Host)
	is.Equal(t, repoDir, cfg.Dir)
	is.Equal(t, 8080, cfg.Port)
	is.Equal(t, "my mugit", cfg.Title)
	is.Equal(t, "git", cfg.SSHUser)
	is.Equal(t, filepath.Join(repoDir, "mugit-ssh.log"), cfg.SSHLogFile)
	is.Equal(t, []string{"key1", "key2", "key3"}, cfg.SSHKeys)
	is.Equal(t, "secret-token", cfg.MirrorGithubToken)
	is.Equal(t, 8*time.Hour, cfg.MirrorInterval)
	is.Equal(t, 5*time.Minute, cfg.CacheHomepage)
	is.Equal(t, 1*time.Minute, cfg.CacheReadme)
	is.Equal(t, 15*time.Minute, cfg.CacheDiff)
	is.Equal(t, true, cfg.FeedsEnabled)
}
