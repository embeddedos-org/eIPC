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

// cmakeOptions returns the -D options that a configure command passes to
// CMake. A shell comment ends the command, and a repeated option keeps its last
// value, as in CMake.
func cmakeOptions(command string) map[string]string {
	options := map[string]string{}
	for _, field := range strings.Fields(command) {
		if strings.HasPrefix(field, "#") {
			break
		}
		if !strings.HasPrefix(field, "-D") {
			continue
		}
		name, value, _ := strings.Cut(strings.TrimPrefix(field, "-D"), "=")
		name, _, _ = strings.Cut(name, ":") // -DNAME:TYPE=value
		options[name] = value
	}
	return options
}

// testsOn reports whether the options switch the C tests on.
func testsOn(options map[string]string) bool {
	return options["BUILD_TESTING"] == "ON" || options["EIPC_BUILD_TESTS"] == "ON"
}

func TestCMakeOptionsAreTheOnesCMakeReceives(t *testing.T) {
	for command, want := range map[string]bool{
		"cmake ..":                                               false,
		"cmake .. -DBUILD_TESTING=ON":                            true,
		"cmake .. -DBUILD_TESTING:BOOL=ON":                       true,
		"cmake .. -DEIPC_BUILD_TESTS=ON":                         true,
		"cmake .. -DCMAKE_BUILD_TYPE=Debug # -DBUILD_TESTING=ON": false,
		"cmake .. -DBUILD_TESTING=ON -DBUILD_TESTING=OFF":        false,
		"cmake .. -DBUILD_TESTING=OFF -DBUILD_TESTING=ON":        true,
	} {
		if got := testsOn(cmakeOptions(command)); got != want {
			t.Errorf("%q: tests on = %v, want %v", command, got, want)
		}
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
				options := cmakeOptions(configure)
				if !testsOn(options) {
					t.Errorf("block %d: %q does not switch the tests on, so ctest finds none", i+1, configure)
				}
				for _, noAsserts := range []string{"Release", "RelWithDebInfo", "MinSizeRel"} {
					if options["CMAKE_BUILD_TYPE"] == noAsserts {
						t.Errorf("block %d: %q builds without assert(), so the tests check nothing", i+1, configure)
					}
				}
			}
		})
	}
}
