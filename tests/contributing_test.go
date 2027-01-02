// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// sdk/c/CMakeLists.txt adds the C tests only when BUILD_TESTING or
// EIPC_BUILD_TESTS is set, and the tests are assert()-based. A document that
// tells the reader to run ctest must therefore configure the build with the
// tests switched on, or ctest reports "No tests were found!!!" and still
// exits 0, and must not pick a build type that defines NDEBUG.

func readDoc(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// ctestBlocks returns the fenced code blocks of a Markdown document that run
// ctest, each as its lines.
func ctestBlocks(doc string) [][]string {
	var blocks [][]string
	for _, m := range regexp.MustCompile("(?s)```[a-z]*\n(.*?)```").FindAllStringSubmatch(doc, -1) {
		lines := strings.Split(strings.TrimRight(m[1], "\n"), "\n")
		for _, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "ctest") {
				blocks = append(blocks, lines)
				break
			}
		}
	}
	return blocks
}

// configureLine returns the block's CMake configure command: the cmake line
// that is not "cmake --build".
func configureLine(block []string) string {
	for _, line := range block {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "cmake ") && !strings.HasPrefix(line, "cmake --build") {
			return line
		}
	}
	return ""
}

func hasArg(command, arg string) bool {
	for _, field := range strings.Fields(command) {
		if field == arg {
			return true
		}
	}
	return false
}

func TestCSDKTestsStillNeedAnOption(t *testing.T) {
	cmake := readDoc(t, "sdk/c/CMakeLists.txt")
	if !strings.Contains(cmake, "if(BUILD_TESTING OR EIPC_BUILD_TESTS)") {
		t.Fatal("sdk/c/CMakeLists.txt no longer guards the tests with BUILD_TESTING or EIPC_BUILD_TESTS: update the checks in this file")
	}
}

func TestDocumentedCTestStepsBuildTheTests(t *testing.T) {
	for doc, want := range map[string]int{"CONTRIBUTING.md": 2, "README.md": 1} {
		t.Run(doc, func(t *testing.T) {
			blocks := ctestBlocks(readDoc(t, doc))
			if len(blocks) != want {
				t.Fatalf("found %d code blocks that run ctest, want %d", len(blocks), want)
			}
			for i, block := range blocks {
				configure := configureLine(block)
				if configure == "" {
					t.Errorf("block %d runs ctest without a cmake configure command", i+1)
					continue
				}
				if !hasArg(configure, "-DBUILD_TESTING=ON") && !hasArg(configure, "-DEIPC_BUILD_TESTS=ON") {
					t.Errorf("block %d: %q does not switch the tests on, so ctest finds none", i+1, configure)
				}
				for _, noAsserts := range []string{"Release", "RelWithDebInfo", "MinSizeRel"} {
					if hasArg(configure, "-DCMAKE_BUILD_TYPE="+noAsserts) {
						t.Errorf("block %d: %q builds without assert(), so the tests check nothing", i+1, configure)
					}
				}
			}
		})
	}
}
