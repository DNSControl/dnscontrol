// Command commitlint checks that a pull request title follows the
// Conventional Commits rules DNSControl uses (see CONTRIBUTING.md).
//
// DNSControl squash-merges pull requests, so the PR title becomes the commit
// message on main, and .goreleaser.yml's changelog.groups match against it.
// Only the title is checked, not the commits inside the PR.
//
// Usage:
//
//	go run ./build/commitlint "fix(p/ROUTE53): correct TTL rounding"
//	echo "fix(p/ROUTE53): correct TTL rounding" | go run ./build/commitlint
//
// It exits 1 if the title fails, 2 on a usage error.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	var title string
	switch len(os.Args) {
	case 1:
		b, err := io.ReadAll(bufio.NewReader(os.Stdin))
		if err != nil {
			fmt.Fprintln(os.Stderr, "commitlint: reading stdin:", err)
			os.Exit(2)
		}
		// The title is the first line; a trailing newline from echo is not
		// part of it.
		title, _, _ = strings.Cut(strings.TrimRight(string(b), "\r\n"), "\n")
		title = strings.TrimSuffix(title, "\r")
	case 2:
		title = os.Args[1]
	default:
		fmt.Fprintln(os.Stderr, `usage: commitlint ["type(scope): subject"]  (or pass the title on stdin)`)
		os.Exit(2)
	}

	if title == "" {
		fmt.Fprintln(os.Stderr, "✖ title may not be empty")
		os.Exit(1)
	}

	problems := lint(title)
	fmt.Printf("⧗ input: %s\n", title)
	if len(problems) == 0 {
		fmt.Println("✔ found 0 problems")
		return
	}
	for _, p := range problems {
		fmt.Printf("✖ %s\n", p)
	}
	fmt.Printf("\n✖ found %d problems\n", len(problems))
	fmt.Println("ⓘ See the \"Pull request titles\" section of CONTRIBUTING.md")
	os.Exit(1)
}
