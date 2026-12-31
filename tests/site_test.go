// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package tests

import (
	"html"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The product page, docs/site/index.html, must only name commands, packages
// and folders that this repository has.

const modulePath = "github.com/embeddedos-org/eipc"

func readSitePage(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "docs", "site", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// siteQuickStart returns the lines of the page's code block as plain text.
func siteQuickStart(t *testing.T) []string {
	t.Helper()
	block := regexp.MustCompile(`(?s)<pre><code>(.*?)</code></pre>`).FindStringSubmatch(readSitePage(t))
	if block == nil {
		t.Fatal("no code block on the page")
	}
	text := html.UnescapeString(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(block[1], ""))
	return strings.Split(text, "\n")
}

func hasGoPackage(dir string) bool {
	files, _ := filepath.Glob(filepath.Join("..", filepath.FromSlash(dir), "*.go"))
	return len(files) > 0
}

func TestSiteModulePath(t *testing.T) {
	gomod, err := os.ReadFile(filepath.Join("..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if first := strings.Fields(string(gomod)); len(first) < 2 || first[1] != modulePath {
		t.Fatalf("go.mod does not declare %s", modulePath)
	}

	found := false
	for _, line := range siteQuickStart(t) {
		if arg, ok := strings.CutPrefix(line, "go get "); ok {
			found = true
			if mod, _, _ := strings.Cut(arg, "@"); mod != modulePath {
				t.Errorf("%q: the module path is %s", line, modulePath)
			}
		}
	}
	if !found {
		t.Error("the quick start has no go get command")
	}
}

func TestSiteGoPackagesExist(t *testing.T) {
	quoted := regexp.MustCompile(`(?i)"github\.com/embeddedos-org/eipc/([^"]+)"`)
	for _, line := range siteQuickStart(t) {
		if m := quoted.FindStringSubmatch(line); m != nil && !hasGoPackage(m[1]) {
			t.Errorf("%q: no package %s", line, m[1])
		}
		if arg, ok := strings.CutPrefix(line, "go run "); ok {
			dir := path.Clean(strings.Fields(arg)[0])
			if !hasGoPackage(dir) {
				t.Errorf("%q: no Go files in %s", line, dir)
			}
		}
	}

	page := strings.ReplaceAll(readSitePage(t), "<wbr>", "")
	rows := regexp.MustCompile(`<td><code>eipc/([^<]+)</code></td>`).FindAllStringSubmatch(page, -1)
	if len(rows) == 0 {
		t.Error("no packages in the table")
	}
	for _, row := range rows {
		if !hasGoPackage(row[1]) {
			t.Errorf("the table names the package eipc/%s, which does not exist", row[1])
		}
	}
}

func TestSiteCMakeSourceDir(t *testing.T) {
	configure := regexp.MustCompile(`cmake (?:-S (\S+) )?-B \S+`)
	found := false
	for _, line := range siteQuickStart(t) {
		m := configure.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		found = true
		if _, err := os.Stat(filepath.Join("..", filepath.FromSlash(m[1]), "CMakeLists.txt")); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
	if !found {
		t.Error("the quick start has no cmake configure command")
	}
}
