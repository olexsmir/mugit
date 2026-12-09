package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"olexsmir.xyz/x/flag"

	"olexsmir.xyz/mugit/internal/config"
	"olexsmir.xyz/mugit/internal/git"
	"olexsmir.xyz/mugit/internal/mirror"
)

func repo(configPath string, args []string) error {
	if len(args) < 1 {
		repoUsage()
		return errUsage
	}

	cmd, args := args[0], args[1:]
	switch cmd {
	case "new":
		return repoNew(configPath, args)
	case "description", "desc":
		return repoDescription(configPath, args)
	case "private":
		return repoPrivate(configPath, args)
	case "set-default":
		return repoSetDefault(configPath, args)
	case "sync":
		return repoSync(configPath, args)
	default:
		return errUsage
	}
}

func repoUsage() {
	fmt.Fprintf(os.Stderr, `mugit repository maintenance tools

Usage: mugit <command> [arguments]

Commands:
    new           create a new repository
    description   change repository description
    private       toggle pirvate status of a repository
    set-default   set default branch of repository
    sync          trigger mirrorer sync [TODO]

Run 'mugit repo <command> -h' for details.
`)
}

func repoNew(configPath string, args []string) error {
	flags := flag.NewFlagSet("repo new", flag.ContinueOnError)
	description := flags.StringShort("description", "d", "", "repository description")
	defaultBranch := flags.String("default", "", "default branch")
	mirrorURL := flags.StringShort("mirror", "m", "", "remote URL(http/https only) to mirror from")
	private := flags.BoolShort("private", "p", false, "mark repository as private")
	flags.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: mugit repo new <repo.git> [flags]\n\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}

	if flags.NArg() != 1 {
		flags.Usage()
		return errUsage
	}
	name := flags.Arg(0)

	if m := *mirrorURL; m != "" {
		if merr := mirror.IsRemoteSupported(m); merr != nil {
			return merr
		}
	}

	config, err := config.Load(configPath)
	if err != nil {
		return err
	}

	path, err := git.Resolve(config.Dir, name)
	if err != nil {
		return err
	}

	if _, err = os.Stat(path); err == nil {
		return fmt.Errorf("repository already exists: %s", name)
	}

	if err = git.Init(path); err != nil {
		return err
	}

	repo, err := git.Open(path, "")
	if err != nil {
		return fmt.Errorf("failed to open repo: %w", err)
	}
	if err := repo.SetPrivate(*private); err != nil {
		return fmt.Errorf("failed to set private status: %w", err)
	}

	if m := *mirrorURL; m != "" {
		if err := repo.SetMirrorRemote(m); err != nil {
			return fmt.Errorf("failed to set mirror remote: %w", err)
		}
	}

	if d := *defaultBranch; d != "" {
		if err := repo.SetDefaultBranch(d); err != nil {
			return fmt.Errorf("failed to set default branch: %w", err)
		}
	}

	if d := *description; d != "" {
		if err := repo.SetDescription(d); err != nil {
			return fmt.Errorf("failed to set description: %w", err)
		}
	}

	return nil
}

func repoDescription(configPath string, args []string) error {
	flags := flag.NewFlagSet("repo description", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprintf(os.Stderr, "Usage: mugit repo description <repo.git> <description>\n") }
	flags.Parse(args)
	if n := flags.NArg(); n < 1 || n > 2 {
		flags.Usage()
		return errUsage
	}

	name := flags.Arg(0)
	description := strings.TrimSpace(flags.Arg(1))

	_, repo, err := loadConfigAndOpenRepo(configPath, name, "")
	if err != nil {
		return err
	}

	// print mode
	if flags.NArg() == 1 {
		desc, err := repo.Description()
		if err != nil {
			return fmt.Errorf("failed to read description: %w", err)
		}
		fmt.Println(desc)
		return nil
	}

	// set mode
	if err := repo.SetDescription(description); err != nil {
		return fmt.Errorf("failed to set description: %w", err)
	}

	return nil
}

func repoPrivate(configPath string, args []string) error {
	flags := flag.NewFlagSet("repo private", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprintf(os.Stderr, "Usage: mugit repo private <repo.git>\n") }
	flags.Parse(args)
	if flags.NArg() != 1 {
		flags.Usage()
		return errUsage
	}

	name := flags.Arg(0)
	_, repo, err := loadConfigAndOpenRepo(configPath, name, "")
	if err != nil {
		return err
	}

	isPrivate, err := repo.IsPrivate()
	if err != nil {
		return fmt.Errorf("failed to get private status: %w", err)
	}

	newStatus := !isPrivate
	if err := repo.SetPrivate(newStatus); err != nil {
		return fmt.Errorf("failed to set private status: %w", err)
	}

	if newStatus {
		fmt.Printf("%s is private\n", git.ResolveName(name))
	} else {
		fmt.Printf("%s is public\n", git.ResolveName(name))
	}
	return nil
}

func repoSetDefault(configPath string, args []string) error {
	flags := flag.NewFlagSet("repo set-default", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprintf(os.Stderr, "Usage: mugit repo set-default <repo.git> <branch>\n") }
	flags.Parse(args)
	if n := flags.NArg(); n < 1 || n > 2 {
		flags.Usage()
		return errUsage
	}

	name := flags.Arg(0)
	branch := strings.TrimSpace(flags.Arg(1))

	_, repo, err := loadConfigAndOpenRepo(configPath, name, "")
	if err != nil {
		return err
	}

	// print mode
	if flags.NArg() == 1 {
		db, err := repo.DefaultBranch()
		if err != nil {
			return fmt.Errorf("failed to read default branch: %w", err)
		}
		fmt.Println(db)
		return nil
	}

	// set mode
	if err := repo.SetDefaultBranch(branch); err != nil {
		return fmt.Errorf("failed to set description: %w", err)
	}

	return nil
}

func repoSync(configPath string, args []string) error {
	flags := flag.NewFlagSet("repo sync", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprintf(os.Stderr, "Usage: mugit sync <repo.git>\n") }
	flags.Parse(args)
	if flags.NArg() != 1 {
		flags.Usage()
		return errUsage
	}

	name := flags.Arg(0)
	config, repo, err := loadConfigAndOpenRepo(configPath, name, "")
	if err != nil {
		return err
	}

	isMirror, err := repo.IsMirror()
	if err != nil {
		return fmt.Errorf("failed to check mirror status: %w", err)
	}
	if !isMirror {
		return fmt.Errorf("repository is not a mirror: %s", name)
	}

	// FIXME: send a message to server to sync the repo
	worker := mirror.NewWorker(config)
	if err := worker.SyncRepo(context.Background(), name); err != nil {
		return fmt.Errorf("failed to sync mirror: %w", err)
	}

	return nil
}

func loadConfigAndOpenRepo(configPath, repoName, repoRef string) (*config.Config, *git.Repo, error) {
	config, err := config.Load(configPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load config: %w", err)
	}

	path, err := git.Resolve(config.Dir, repoName)
	if err != nil {
		return config, nil, fmt.Errorf("failed to resolve repo name: %w", err)
	}

	repo, err := git.Open(path, repoRef)
	if err != nil {
		return config, nil, fmt.Errorf("failed to open repo: %w", err)
	}

	return config, repo, nil
}
