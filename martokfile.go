package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// martokfileNames are the names of the configuration file, in the order in
// which they are looked up in a directory.
var martokfileNames = []string{"Martokfile", "martokfile"}

// target is an output file of a Martokfile and the arguments that build it.
type target struct {
	// Output is the filename of the output file relative to the directory of
	// the Martokfile.
	Output string
	// Args are the command line arguments. Relative filenames in them are
	// relative to the directory of the output file.
	Args []string
}

// findMartokfile returns the filename of the Martokfile in the directory or
// in the nearest parent directory that has one. It returns an empty string if
// there is none.
func findMartokfile(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		for _, name := range martokfileNames {
			filename := filepath.Join(dir, name)
			info, err := os.Stat(filename)
			if err == nil && !info.IsDir() {
				return filename, nil
			}
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

// readMartokfile reads the targets of a Martokfile.
func readMartokfile(filename string) ([]target, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return parseMartokfile(filepath.Base(filename), file)
}

// parseMartokfile parses the targets of a Martokfile. Each line that is not
// empty and not a comment starting with "#" has an output filename, a colon
// and the command line arguments. Environment variables in the arguments are
// expanded. The name is used in error messages.
func parseMartokfile(name string, r io.Reader) ([]target, error) {
	var (
		targets []target
		outputs = make(map[string]int)
		scanner = bufio.NewScanner(r)
	)
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		output, rest, found := strings.Cut(line, ":")
		if !found {
			return nil, fmt.Errorf("%s:%d: missing ':' after the output filename", name, lineNumber)
		}
		output = strings.TrimSpace(output)
		if output == "" {
			return nil, fmt.Errorf("%s:%d: missing output filename", name, lineNumber)
		}
		output = filepath.Clean(output)
		if !filepath.IsLocal(output) {
			return nil, fmt.Errorf("%s:%d: output filename %s is outside of the directory of the %s", name, lineNumber, output, name)
		}
		if previous, ok := outputs[output]; ok {
			return nil, fmt.Errorf("%s:%d: output filename %s already used in line %d", name, lineNumber, output, previous)
		}
		args, err := splitArgs(os.ExpandEnv(rest))
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", name, lineNumber, err)
		}
		outputs[output] = lineNumber
		targets = append(targets, target{Output: output, Args: args})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return targets, nil
}

// splitArgs splits a line into arguments at white space. Text in double or
// single quotes belongs to one argument. Backslashes have no special meaning,
// so that Windows paths need no escaping.
func splitArgs(s string) ([]string, error) {
	var (
		args    []string
		current strings.Builder
		inArg   bool
		quote   rune
	)
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inArg = r, true
		case r == ' ' || r == '\t':
			if inArg {
				args = append(args, current.String())
				current.Reset()
				inArg = false
			}
		default:
			current.WriteRune(r)
			inArg = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("missing closing quote %c", quote)
	}
	if inArg {
		args = append(args, current.String())
	}
	return args, nil
}

// findTarget returns the target of the Martokfile in the directory that
// builds the output file.
func findTarget(targets []target, martokDir, outputFilename string) (target, bool) {
	output, err := filepath.Abs(outputFilename)
	if err != nil {
		return target{}, false
	}
	for _, t := range targets {
		if filepath.Join(martokDir, t.Output) == output {
			return t, true
		}
	}
	return target{}, false
}
