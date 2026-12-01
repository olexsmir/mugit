package config

import (
	"testing"

	"olexsmir.xyz/x/is"
)

func TestCheckPort(t *testing.T) {
	is.Err(t, checkPort(1), nil)
	is.Err(t, checkPort(80), nil)
	is.Err(t, checkPort(65535), nil)

	is.Err(t, checkPort(0), "must be between")
	is.Err(t, checkPort(-1), "must be between")
	is.Err(t, checkPort(65536), "must be between")
}

func TestConfig_Validate(t *testing.T) {
	tests := map[string]struct {
		c        Config
		expected any
	}{
		"minimal": {c: Config{Host: "example.com", Dir: t.TempDir()}},
		"minimal with ssh": {
			c: Config{
				Host:       "example.com",
				Dir:        t.TempDir(),
				SSHEnabled: true,
			},
		},
		"nSSHEnabledset host": {
			c:        Config{Dir: t.TempDir()},
			expected: "host is required",
		},
		"invalid host": {
			c:        Config{Host: "https://example.com", Dir: t.TempDir()},
			expected: "host shouldn't include protocol",
		},
		"invalid dir": {
			c:        Config{Host: "example.com", Dir: "nonexistent"},
			expected: "dir",
		},
		"invalid port": {
			expected: "port",
			c: Config{
				Host: "example.com",
				Dir:  t.TempDir(),
				Port: -1,
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tt.c.ensureDefaults()
			err := tt.c.validate()
			is.Err(t, err, tt.expected)
		})
	}
}
