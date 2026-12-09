package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"time"

	"olexsmir.xyz/x/semver"

	"olexsmir.xyz/mugit/internal/config"
	"olexsmir.xyz/mugit/internal/ssh"
)

var gitVersionRe = regexp.MustCompile(`git version (\d+\.\d+(?:\.\d+)?)`)

func doctor(configPath string) error {
	failed := false
	say := func(ok bool, format string, args ...any) {
		if !ok {
			failed = true
		}
		fmt.Printf(format+"\n", args...)
	}

	// git
	gitPath, err := exec.LookPath("git")
	if err != nil {
		say(false, "git: not found in $PATH")
	} else {
		say(true, "git: ok (%s)", gitPath)

		// version
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		out, verr := exec.CommandContext(ctx, gitPath, "--version").Output()
		m := gitVersionRe.FindSubmatch(out)
		switch {
		case verr != nil || m == nil:
			say(false, "git version: could not determine")
		case semver.Compare("v"+string(m[1]), "v2.34") < 0:
			say(false, "git version: found %s, need >= 2.34", m[1])
		default:
			say(true, "git version: ok (%s)", m[1])
		}
	}

	// config
	cfg, err := config.Load(configPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		say(false, "config: not found (%s)", configPath)
	case err != nil:
		say(false, "config: %s: invalid: %v", configPath, err)
	default:
		say(true, "config: ok (%s)", configPath)

		// repo dir
		switch f, err := os.Stat(cfg.Dir); {
		case err != nil:
			say(false, "repos: %s: %v", cfg.Dir, err)
		case !f.IsDir():
			say(false, "repos: %s is not a directory", cfg.Dir)
		default:
			say(true, "repos: ok (%s)", cfg.Dir)
		}

		// port
		if l, err := net.Listen("tcp", net.JoinHostPort(cfg.Bind, strconv.Itoa(cfg.Port))); err != nil {
			say(false, "port: %d unavailable (%v)", cfg.Port, err)
		} else {
			l.Close()
			say(true, "port: %d ok", cfg.Port)
		}
	}

	// ssh keys are correct
	if cfg.SSHEnabled {
		_, err := ssh.NewShell(cfg)
		if err != nil {
			say(false, "ssh: %v", err)
		} else {
			say(true, "ssh: ok")
		}
	}

	if failed {
		return errors.New("doctor found problems")
	}
	return nil
}
