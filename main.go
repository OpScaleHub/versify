// Versify automates semantic versioning from Conventional Commits.
// It prints the computed version to stdout and logs progress to stderr.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/OpScaleHub/versify/internal/config"
	"github.com/OpScaleHub/versify/internal/release"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("versify", flag.ContinueOnError)
	fs.SetOutput(stderr)

	prefix := fs.String("prefix", "v", "The prefix for the version tag (e.g., 'v', 'k8s-')")
	baseline := fs.String("baseline", "", "A SemVer version or Git ref to use as the starting point instead of the latest tag")
	addSuffix := fs.Bool("add-suffix", false, "Always add a suffix to the version (e.g., for pre-releases or builds)")
	suffixFormat := fs.String("suffix-format", "short-hash", "The format for the suffix (short-hash, datetime)")
	prerelease := fs.String("prerelease", "", "A SemVer prerelease identifier (e.g., 'rc' or 'rc.1')")
	buildMetadata := fs.String("build-metadata", "", "SemVer build metadata (e.g., 'build.1')")
	initialVersion := fs.String("initial-version", "0.0.0", "Version to start from when no release tag exists")
	path := fs.String("path", "", "Only analyze commits touching this path")
	configPath := fs.String("config", "", "Path to a configuration file (default: ./.versify.yaml)")
	noConfig := fs.Bool("no-config", false, "Ignore any configuration file")
	dir := fs.String("dir", ".", "Directory of the Git repository to analyze")
	jsonOutput := fs.Bool("json", false, "Print the full result as JSON instead of the version string")
	githubOutput := fs.Bool("github-output", false, "Write GitHub Actions outputs to $GITHUB_OUTPUT")
	verbose := fs.Bool("verbose", false, "Log every analyzed commit and its parsed bump to stderr")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	var cfg config.Config
	var err error
	if *noConfig {
		cfg = config.Default()
	} else {
		cfg, err = config.Load(*configPath, *dir)
		if err != nil {
			return err
		}
	}

	// Only flags explicitly provided on the command line override the config file.
	set := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["prefix"] {
		cfg.Prefix = *prefix
	}
	if set["add-suffix"] {
		cfg.AddSuffix = *addSuffix
	}
	if set["suffix-format"] {
		cfg.SuffixFormat = *suffixFormat
	}
	if set["prerelease"] {
		cfg.Prerelease = *prerelease
	}
	if set["build-metadata"] {
		cfg.BuildMetadata = *buildMetadata
	}
	if set["initial-version"] {
		cfg.InitialVersion = *initialVersion
	}
	if set["path"] {
		cfg.Path = *path
	}

	result, err := release.Compute(cfg, release.Options{
		Dir:      *dir,
		Baseline: *baseline,
		Verbose:  *verbose,
		Stderr:   stderr,
	})
	if err != nil {
		return err
	}

	if *jsonOutput {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(stdout, result.NewVersion)
	}

	if *githubOutput {
		outputPath := os.Getenv("GITHUB_OUTPUT")
		if outputPath == "" {
			return fmt.Errorf("--github-output requires GITHUB_OUTPUT to be set")
		}
		if err := release.WriteGitHubOutput(result, outputPath); err != nil {
			return err
		}
	}
	return nil
}
