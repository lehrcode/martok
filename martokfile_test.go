package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		line    string
		want    []string
		wantErr bool
	}{
		{line: "", want: nil},
		{line: "  \t ", want: nil},
		{line: "-f pdf input.md", want: []string{"-f", "pdf", "input.md"}},
		{line: `  -a "Christian Winkler"   -t 'Der "Titel"'`, want: []string{"-a", "Christian Winkler", "-t", `Der "Titel"`}},
		{line: `--title="A B"C`, want: []string{"--title=A BC"}},
		{line: `-t ""`, want: []string{"-t", ""}},
		{line: `-s C:\styles\theme.css`, want: []string{"-s", `C:\styles\theme.css`}},
		{line: `-a "Christian`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			got, err := splitArgs(tt.line)
			if (err != nil) != tt.wantErr {
				t.Fatalf("splitArgs() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("splitArgs() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseMartokfile(t *testing.T) {
	t.Setenv("MARTOK_TEST_AUTHOR", "Erika Mustermann")
	tests := []struct {
		name    string
		source  string
		want    []target
		wantErr string
	}{
		{
			name: "comments, blank lines and targets",
			source: "# comment\n\n   \t\n  # indented comment\n" +
				`myfile.pdf: -a "Christian Winkler" -s "styles/theme.css" -f pdf myfile.md` + "\n" +
				"  subdir/mydoc.html :-s ../styles/theme.css myfile.md  \r\n" +
				"empty.html:\n",
			want: []target{
				{Output: "myfile.pdf", Args: []string{"-a", "Christian Winkler", "-s", "styles/theme.css", "-f", "pdf", "myfile.md"}},
				{Output: filepath.Join("subdir", "mydoc.html"), Args: []string{"-s", "../styles/theme.css", "myfile.md"}},
				{Output: "empty.html"},
			},
		},
		{
			name:   "environment variables",
			source: `doc.pdf: -a "${MARTOK_TEST_AUTHOR}" -t $MARTOK_TEST_MISSING doc.md`,
			want:   []target{{Output: "doc.pdf", Args: []string{"-a", "Erika Mustermann", "-t", "doc.md"}}},
		},
		{name: "missing colon", source: "\ndoc.pdf -f pdf doc.md\n", wantErr: "Martokfile:2: missing ':'"},
		{name: "missing output filename", source: " : doc.md", wantErr: "Martokfile:1: missing output filename"},
		{name: "output outside of the directory", source: "../doc.pdf: doc.md", wantErr: "Martokfile:1: output filename"},
		{name: "missing closing quote", source: `doc.pdf: -a "Erika`, wantErr: "Martokfile:1: missing closing quote"},
		{name: "duplicate output", source: "doc.pdf: a.md\n./doc.pdf: b.md", wantErr: "Martokfile:2: output filename doc.pdf already used in line 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseMartokfile("Martokfile", strings.NewReader(tt.source))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseMartokfile() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.EqualFunc(got, tt.want, func(a, b target) bool {
				return a.Output == b.Output && slices.Equal(a.Args, b.Args)
			}) {
				t.Errorf("parseMartokfile() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFindMartokfile(t *testing.T) {
	root := t.TempDir()
	upper := filepath.Join(root, "upper")
	lower := filepath.Join(root, "lower")
	writeTestFile(t, filepath.Join(upper, "Martokfile"), "")
	writeTestFile(t, filepath.Join(upper, "sub", "dir", "doc.md"), "")
	writeTestFile(t, filepath.Join(lower, "martokfile"), "")
	// A directory with the name is not a Martokfile.
	writeTestFile(t, filepath.Join(lower, "sub", "Martokfile", "doc.md"), "")

	tests := []struct {
		dir  string
		want string
	}{
		{dir: upper, want: filepath.Join(upper, "Martokfile")},
		{dir: filepath.Join(upper, "sub", "dir"), want: filepath.Join(upper, "Martokfile")},
		{dir: filepath.Join(lower, "sub"), want: filepath.Join(lower, "martokfile")},
	}
	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			got, err := findMartokfile(tt.dir)
			if err != nil {
				t.Fatal(err)
			}
			// The name may differ in case on a case-insensitive file system.
			if !strings.EqualFold(got, tt.want) {
				t.Errorf("findMartokfile() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFindTarget(t *testing.T) {
	root := t.TempDir()
	targets := []target{
		{Output: "doc.pdf", Args: []string{"a"}},
		{Output: filepath.Join("subdir", "doc.pdf"), Args: []string{"b"}},
	}
	tests := []struct {
		name   string
		cwd    string
		output string
		want   string
		wantOK bool
	}{
		{name: "in the root", cwd: root, output: "doc.pdf", want: "a", wantOK: true},
		{name: "in the subdirectory", cwd: filepath.Join(root, "subdir"), output: "doc.pdf", want: "b", wantOK: true},
		{name: "subdirectory from the root", cwd: root, output: filepath.Join("subdir", ".", "doc.pdf"), want: "b", wantOK: true},
		{name: "parent from the subdirectory", cwd: filepath.Join(root, "subdir"), output: filepath.Join("..", "doc.pdf"), want: "a", wantOK: true},
		{name: "no target", cwd: root, output: "other.pdf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.MkdirAll(tt.cwd, 0755); err != nil {
				t.Fatal(err)
			}
			t.Chdir(tt.cwd)
			got, ok := findTarget(targets, root, tt.output)
			if ok != tt.wantOK {
				t.Fatalf("findTarget() ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && got.Args[0] != tt.want {
				t.Errorf("findTarget() = %v, want the target with the arguments %q", got, tt.want)
			}
		})
	}
}
