package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"olexsmir.xyz/mugit/internal/config"
	"olexsmir.xyz/mugit/internal/ssh"
)

// TODO: better error message
var errSSHDisabled = errors.New("ssh is disabled")

func shell(configPath string, args []string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// FIXME: ??? check if SSH_COMMENTION is set
	if !cfg.SSHEnabled {
		return errSSHDisabled
	}

	ssh, err := ssh.NewShell(cfg)
	if err != nil {
		return err
	}

	if len(args) > 0 && args[0] == "keys" {
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "Usage: mugit shell keys <fingerprint>")
			return errUsage
		}
		return shellKeys(ssh, args[1])
	}
	return shellShell(ssh)
}

func shellShell(ssh *ssh.Shell) error {
	command := os.Getenv("SSH_ORIGINAL_COMMAND")
	if err := ssh.HandleCommand(context.Background(), command, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "%s: command failed: %v\n", command, err)
		os.Exit(1)
		return nil
	}
	return nil
}

func shellKeys(sh *ssh.Shell, fingerprint string) error {
	if fingerprint == "" {
		return fmt.Errorf("fingerprint is not provided")
	}

	executablePath, err := os.Executable()
	if err != nil {
		return err
	}

	out := sh.AuthorizedKeys(executablePath)
	_, _ = fmt.Fprint(os.Stdout, out)
	return nil
}
