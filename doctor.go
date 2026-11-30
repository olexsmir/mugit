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
	"time"

	"olexsmir.xyz/x/semver"

	"olexsmir.xyz/mugit/internal/config"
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
		switch f, err := os.Stat(cfg.Repo.Dir); {
		case err != nil:
			say(false, "repos: %s: %v", cfg.Repo.Dir, err)
		case !f.IsDir():
			say(false, "repos: %s is not a directory", cfg.Repo.Dir)
		default:
			say(true, "repos: ok (%s)", cfg.Repo.Dir)
		}

		// port
		if l, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Server.Port)); err != nil {
			say(false, "port: %d unavailable (%v)", cfg.Server.Port, err)
		} else {
			l.Close()
			say(true, "port: %d ok", cfg.Server.Port)
		}
	}

	if failed {
		return errors.New("doctor found problems")
	}
	return nil
}
