package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

func main() {
	only := flag.Bool("migrations", false, "only check SQL migration filenames and versions")
	base := flag.String("base", "", "compare migration versions with a Git reference")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := check(*base, *only); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Checks passed")
}

func check(base string, only bool) error {
	fmt.Println("==> SQL migration filenames and versions")
	var existing []string
	if base != "" {
		commit, err := exec.Command("git", "rev-parse", "--verify", "--end-of-options", base+"^{commit}").Output()
		if err != nil {
			return fmt.Errorf("cannot resolve base %q: %w", base, err)
		}
		files, err := exec.Command("git", "ls-tree", "-z", "--name-only", strings.TrimSpace(string(commit))+":server/migrations").Output()
		if err != nil {
			return fmt.Errorf("read base migrations: %w", err)
		}
		existing = strings.Split(string(files), "\x00")
	}
	entries, err := os.ReadDir("migrations")
	if err != nil {
		return err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, entry.Name())
		}
	}
	if err := validate(files, existing); err != nil || only {
		return err
	}
	fmt.Println("==> gofmt")
	out, err := exec.Command("gofmt", "-l", "./cmd", "./internal", "./migrations").CombinedOutput()
	if err != nil || len(bytes.TrimSpace(out)) != 0 {
		return fmt.Errorf("gofmt check failed: %s %v", out, err)
	}
	for _, args := range [][]string{
		{"go", "vet", "./..."}, {"go", "test", "./..."},
		{"go", "run", "golang.org/x/vuln/cmd/govulncheck@latest", "./..."},
		{"npm", "test"}, {"npm", "run", "typecheck"}, {"npm", "run", "lint"},
	} {
		fmt.Println("==>", strings.Join(args, " "))
		cmd := exec.Command(args[0], args[1:]...)
		if args[0] == "npm" {
			if runtime.GOOS == "windows" {
				cmd = exec.Command("cmd.exe", append([]string{"/d", "/c", "npm.cmd"}, args[1:]...)...)
			}
			cmd.Dir = filepath.Join("..", "frontend")
		}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}

var migration = regexp.MustCompile(`^(([0-9]{6})_[a-z0-9]+(?:_[a-z0-9]+)*)\.(up|down)\.sql$`)
var historical = regexp.MustCompile(`^([0-9]+)_.*\.(up|down)\.sql$`)

func validate(files, existing []string) error {
	if len(files) == 0 {
		return errors.New("no SQL migrations found")
	}
	base := make(map[string]bool)
	latest := 0
	for _, name := range existing {
		if match := historical.FindStringSubmatch(name); match != nil {
			version, _ := strconv.Atoi(match[1])
			latest = max(latest, version)
			base[name] = true
		}
	}
	prefixes := make(map[int]string)
	seen := make(map[string]bool)
	for _, name := range files {
		match := migration.FindStringSubmatch(name)
		if match == nil {
			return fmt.Errorf("invalid migration filename: %s", name)
		}
		version, _ := strconv.Atoi(match[2])
		if version == 0 {
			return fmt.Errorf("migration version must be positive: %s", name)
		}
		if prev, ok := prefixes[version]; ok && prev != match[1] {
			return fmt.Errorf("duplicate migration version: %s and %s", prev, match[1])
		}
		if !base[name] && version <= latest {
			return fmt.Errorf("new migration %s must be newer than base version %d", name, latest)
		}
		prefixes[version], seen[name] = match[1], true
	}
	for _, prefix := range prefixes {
		if !seen[prefix+".up.sql"] || !seen[prefix+".down.sql"] {
			return fmt.Errorf("missing up/down migration pair: %s", prefix)
		}
	}
	return nil
}
