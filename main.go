package main

import (
	"errors"
	"fmt"
	"os"

	"olexsmir.xyz/mugit/internal/config"
	"olexsmir.xyz/x/flag"
)

// NOTE: sets during build
// go build -ldflags="-X 'main.mugitVersion=v1.0.0'"
var mugitVersion = "develop"

func main() {
	cfgPath := flag.StringShort("config", "c", "", "path to configfile")
	flag.Usage = usage
	flag.SetInterspersed(false)
	flag.Parse()
	if flag.NArg() < 1 {
		usage()
		os.Exit(2)
	}

	cmd := flag.Arg(0)
	args := flag.Args()[1:]
	configPath := config.PathOrDefault(*cfgPath)

	var err error
	switch cmd {
	case "serve":
		err = serve(configPath)
	case "repo":
		err = repo(configPath, args)
	case "shell":
		err = shell(configPath, args)
	case "doctor":
		err = doctor(configPath)
	case "version":
		fmt.Printf("mugit version %s\n", mugitVersion)
		return
	case "help":
		usage()
		return
	default:
		usage()
		err = errUsage
	}

	if err != nil {
		if errors.Is(err, errUsage) {
			os.Exit(2) // usage already printed by the command
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var errUsage = errors.New("usage error")

func usage() {
	fmt.Fprintf(os.Stderr, `mugit is a git server that Olex likes.

Usage: mugit <command> [arguments]

Commands:
    serve      starts a web server
    doctor     check mugit install TODO:
    repo       repository maintenance
    shell      helpers used by ssh shell
    versions   prints mugit version
    help       prints help

Run 'mugit <command> -h' for details.
`)
}
