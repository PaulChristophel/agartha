// Command changelog builds the next release's section of CHANGELOG.md from the fragments in
// changelog/, checks the fragments, or prints a release's notes.
//
//	go run ./server/changelog/cmd/changelog check
//	go run ./server/changelog/cmd/changelog draft
//	go run ./server/changelog/cmd/changelog build [-version 0.66.0] [-date 2027-01-04]
//	go run ./server/changelog/cmd/changelog notes 0.66.0
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/PaulChristophel/agartha/server/changelog"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "changelog:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: changelog check|draft|build|notes VERSION")
	}
	command := args[0]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	dir := flags.String("dir", "changelog", "the directory of the fragments")
	file := flags.String("file", "CHANGELOG.md", "the changelog")
	manifest := flags.String("manifest", ".release-please-manifest.json", "where Release Please keeps the version")
	version := flags.String("version", "", "the release's version; read from the manifest if empty")
	date := flags.String("date", time.Now().UTC().Format(time.DateOnly), "the release's date")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}

	switch command {
	case "check":
		fragments, err := changelog.ReadFragments(*dir)
		if err != nil {
			return err
		}
		fmt.Printf("%d fragments are fine\n", len(fragments))
		return nil

	case "notes":
		if flags.NArg() != 1 {
			return errors.New("usage: changelog notes VERSION")
		}
		md, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		release, ok := changelog.Find(changelog.Parse(md), flags.Arg(0))
		if !ok {
			return fmt.Errorf("%s has no release %s", *file, flags.Arg(0))
		}
		fmt.Println(release.Notes)
		return nil

	case "draft", "build":
		if *version == "" && command == "draft" {
			// Release Please picks the version when it opens the release pull request.
			*version = "Unreleased"
		}
		if *version == "" {
			v, err := readManifest(*manifest)
			if err != nil {
				return err
			}
			*version = v
		}
		fragments, err := changelog.ReadFragments(*dir)
		if err != nil {
			return err
		}
		section := changelog.Render(*version, *date, fragments)
		if command == "draft" {
			fmt.Print(section)
			return nil
		}
		md, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		if _, ok := changelog.Find(changelog.Parse(md), *version); ok {
			fmt.Printf("%s already has %s\n", *file, *version)
			return nil
		}
		out, err := changelog.Insert(md, section)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*file, out, 0o644); err != nil {
			return err
		}
		for _, f := range fragments {
			if err := os.Remove(f.Path); err != nil {
				return err
			}
		}
		fmt.Printf("added %s to %s from %d fragments\n", *version, *file, len(fragments))
		return nil
	}
	return fmt.Errorf("unknown command %q", command)
}

func readManifest(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var versions map[string]string
	if err := json.Unmarshal(b, &versions); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	v := versions["."]
	if v == "" {
		return "", fmt.Errorf("%s has no version for \".\"", path)
	}
	return v, nil
}
