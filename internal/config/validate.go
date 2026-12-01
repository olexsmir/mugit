package config

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var validUserNameRe = regexp.MustCompile("^[a-z_][a-z0-9_-]{0,31}$")

func (c Config) validate() error {
	var errs []error

	if c.Host == "" {
		errs = append(errs, errors.New("host is required"))
	}

	if strings.HasPrefix(c.Host, "http") {
		errs = append(errs, errors.New("host shouldn't include protocol"))
	}

	if !isDirExists(c.Dir) {
		errs = append(errs, fmt.Errorf("dir seems to be an invalid path"))
	}

	if err := checkPort(c.Port); err != nil {
		errs = append(errs, fmt.Errorf("port %w", err))
	}

	if c.SSHEnabled {
		if !validUserNameRe.MatchString(c.SSHUser) {
			errs = append(errs, fmt.Errorf("ssh-user must be correct linux user name(^[a-z_][a-z0-9_-]{0,31}$)"))
		}
	}

	return errors.Join(errs...)
}

func checkPort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("must be between 1 and 65535, got %d", port)
	}
	return nil
}
