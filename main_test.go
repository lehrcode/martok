package main

import (
	"cmp"
	"errors"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/parser"
)

func TestResolveFormat(t *testing.T) {
	tests := []struct {
		name           string
		format         string
		outputFilename string
		htmlInput      bool
		want           string
		wantErr        bool
	}{
		{name: "default is html", want: formatHTML},
		{name: "html output filename", outputFilename: "out.html", want: formatHTML},
		{name: "pdf output filename", outputFilename: "out.pdf", want: formatPDF},
		{name: "pdf output filename in upper case", outputFilename: "OUT.PDF", want: formatPDF},
		{name: "explicit pdf", format: formatPDF, want: formatPDF},
		{name: "explicit format wins over the output filename", format: formatHTML, outputFilename: "out.pdf", want: formatHTML},
		{name: "html input defaults to pdf", htmlInput: true, want: formatPDF},
		{name: "html input with pdf output filename", outputFilename: "out.pdf", htmlInput: true, want: formatPDF},
		{name: "html input with other output filename", outputFilename: "out", htmlInput: true, want: formatPDF},
		{name: "html input with html output filename", outputFilename: "out.html", htmlInput: true, wantErr: true},
		{name: "html input with explicit html", format: formatHTML, htmlInput: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveFormat(tt.format, tt.outputFilename, tt.htmlInput)
			if (err != nil) != tt.wantErr {
				t.Fatalf("resolveFormat() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("resolveFormat() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderPageTemplate(t *testing.T) {
	savedDocument := document
	t.Cleanup(func() { outputTemplate, document = nil, savedDocument })
	document = Document{
		Author:       "Erika Mustermann",
		LastModified: time.Date(2026, time.March, 7, 23, 59, 0, 0, time.Local),
		PDFMargin:    0.8,
	}

	// The embedded template defines the header and the footer, but they are
	// not part of the HTML document.
	outputTemplate = template.Must(template.New("template.gohtml").Funcs(tplFuncs).Parse(outputTemplateSource))
	if header := mustRenderPageTemplate(t, "page-header"); header != "<span></span>" {
		t.Errorf(`renderPageTemplate("page-header") = %q, want an empty span`, header)
	}
	footer := mustRenderPageTemplate(t, "page-footer")
	for _, want := range []string{"Erika Mustermann", `class="pageNumber"`, `class="totalPages"`, "2026-03-07", "padding: 0 0.8in"} {
		if !strings.Contains(footer, want) {
			t.Errorf(`renderPageTemplate("page-footer") = %q, want it to contain %q`, footer, want)
		}
	}
	if strings.Contains(footer, "<img") {
		t.Errorf(`renderPageTemplate("page-footer") = %q, want no image`, footer)
	}

	// An AI generated document has the image in front of the author.
	document.AIGenerated = true
	footer = mustRenderPageTemplate(t, "page-footer")
	image, author := strings.Index(footer, `<img src="data:image/svg`), strings.Index(footer, "Erika Mustermann")
	if image < 0 || image > author {
		t.Errorf("the page footer has the image at %d and the author at %d, want the image in front of the author", image, author)
	}
	var html strings.Builder
	if err := outputTemplate.Execute(&html, document); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html.String(), "pageNumber") {
		t.Error("the HTML document contains the page footer")
	}
	if !strings.Contains(html.String(), `<meta name="author" content="Erika Mustermann">`) {
		t.Error("the HTML document does not name the author")
	}

	// A template without the header and footer templates has none.
	outputTemplate = template.Must(template.New("custom.gohtml").Funcs(tplFuncs).Parse("{{ .Body }}"))
	for _, name := range []string{"page-header", "page-footer"} {
		if rendered := mustRenderPageTemplate(t, name); rendered != "" {
			t.Errorf("renderPageTemplate(%q) = %q, want an empty string", name, rendered)
		}
	}
}

func mustRenderPageTemplate(t *testing.T, name string) string {
	t.Helper()
	rendered, err := renderPageTemplate(name)
	if err != nil {
		t.Fatal(err)
	}
	return rendered
}

func TestRenderHTMLDiagrams(t *testing.T) {
	savedDocument, savedInputFiles := document, inputFiles
	t.Cleanup(func() {
		outputTemplate, document, inputFiles = nil, savedDocument, savedInputFiles
		mermaidModuleURL, plantUMLURLPrefix = "", ""
	})
	outputTemplate = template.Must(template.New("custom.gohtml").Funcs(tplFuncs).Parse("{{ .Body }}"))
	input := filepath.Join(t.TempDir(), "diagrams.md")
	source := "```mermaid\ngraph TD; A-->B;\n```\n\n```plantuml\n@startuml\nBob -> Alice : hello\n@enduml\n```\n"
	if err := os.WriteFile(input, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	inputFiles = []string{input}

	tests := []struct {
		name              string
		mermaidModuleURL  string
		plantUMLURLPrefix string
		want              []string
	}{
		{
			name: "defaults",
			want: []string{
				"import mermaid from 'https://cdn.jsdelivr.net/npm/mermaid@latest/dist/mermaid.esm.min.mjs';",
				`<img src="https://www.plantuml.com/plantuml/svg/`,
			},
		},
		{
			name:              "custom URLs",
			mermaidModuleURL:  "/js/mermaid.esm.min.mjs",
			plantUMLURLPrefix: "http://localhost:8080/png/",
			want: []string{
				"import mermaid from '/js/mermaid.esm.min.mjs';",
				`<img src="http://localhost:8080/png/`,
			},
		},
		{
			name:              "PlantUML URL prefix without a trailing slash",
			plantUMLURLPrefix: "http://localhost:8080/png",
			want:              []string{`<img src="http://localhost:8080/png/`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			document = Document{}
			mermaidModuleURL, plantUMLURLPrefix = tt.mermaidModuleURL, tt.plantUMLURLPrefix
			rendered, err := renderHTML()
			if err != nil {
				t.Fatal(err)
			}
			html := string(rendered)
			for _, want := range append(tt.want, `<pre class="mermaid">`) {
				if !strings.Contains(html, want) {
					t.Errorf("renderHTML() = %q, want it to contain %q", html, want)
				}
			}
		})
	}
}

func TestLastModified(t *testing.T) {
	dir := t.TempDir()
	older, newer := filepath.Join(dir, "older.md"), filepath.Join(dir, "newer.md")
	want := time.Date(2026, time.March, 7, 12, 0, 0, 0, time.Local)
	for filename, modified := range map[string]time.Time{older: want.Add(-48 * time.Hour), newer: want} {
		writeTestFile(t, filename, "text")
		if err := os.Chtimes(filename, modified, modified); err != nil {
			t.Fatal(err)
		}
	}

	for _, filenames := range [][]string{{older, newer}, {newer, older}} {
		got, err := lastModified(filenames)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Equal(want) {
			t.Errorf("lastModified() = %v, want %v", got, want)
		}
	}
	if _, err := lastModified([]string{filepath.Join(dir, "missing.md")}); err == nil {
		t.Error("lastModified() of a missing file: want an error")
	}
}

func TestFileOwners(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first.md"), filepath.Join(dir, "second.md")
	writeTestFile(t, first, "text")
	writeTestFile(t, second, "text")

	owner, err := fileOwner(first)
	if err != nil {
		t.Skipf("owner of the file not available: %v", err)
	}
	if owner == "" {
		t.Fatal("fileOwner() returned no username")
	}
	// Both files have the same owner, who is named once. A file without a
	// known owner is skipped.
	if got := fileOwners([]string{first, second, filepath.Join(dir, "missing.md")}); got != owner {
		t.Errorf("fileOwners() = %q, want %q", got, owner)
	}
}

func TestFirstHeadingText(t *testing.T) {
	tests := []struct {
		name    string
		sources []string
		want    string
	}{
		{
			name:    "first heading of any level without markup",
			sources: []string{"intro\n\n## The *first* `heading` &amp; [more](https://example.com)\n\n# Second\n"},
			want:    "The first heading & more",
		},
		{
			name:    "setext heading in a container",
			sources: []string{"> Quoted\n> heading\n> ======\n\n# Second\n"},
			want:    "Quoted heading",
		},
		{
			name:    "headings without text are skipped",
			sources: []string{"#\n\n## ![](image.png)\n\n### Third\n"},
			want:    "Third",
		},
		{
			name:    "heading in a following file",
			sources: []string{"just text\n", "", "# Appendix\n"},
			want:    "Appendix",
		},
		{
			name:    "no heading",
			sources: []string{"just text\n", "- list\n"},
			want:    "",
		},
	}

	mdParser := parser.New()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				sources   [][]byte
				documents []ast.Node
			)
			for _, source := range tt.sources {
				sources = append(sources, []byte(source))
				documents = append(documents, mdParser.Parse([]byte(source)))
			}
			if got := firstHeadingText(documents, sources); got != tt.want {
				t.Errorf("firstHeadingText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	t.Cleanup(resetFlags)
	t.Setenv("MARTOK_TEST_TITLE", "Title from the environment")
	const martokfile = "# Documents\n\n" +
		`subdir/doc.html: -s "../styles/theme.css" -t "${MARTOK_TEST_TITLE}" doc.md` + "\n" +
		"  index.html: -m templates/page.gohtml subdir/doc.md\n"

	tests := []struct {
		name    string
		cwd     string
		args    []string
		want    map[string][]string
		wantErr string
	}{
		{
			name: "target in the current directory",
			cwd:  "subdir",
			args: []string{"-o", "doc.html"},
			want: map[string][]string{
				"subdir/doc.html": {`href="../styles/theme.css"`, "<title>Title from the environment</title>", "<h1"},
			},
		},
		{
			name: "target in a subdirectory with further arguments",
			args: []string{"-o", "subdir/doc.html", "-t", "Other title", "-s", "extra.css"},
			want: map[string][]string{
				"subdir/doc.html": {`href="../styles/theme.css"`, `href="extra.css"`, "<title>Other title</title>"},
			},
		},
		{
			name: "target with a template",
			cwd:  "subdir",
			args: []string{"--output=../index.html"},
			want: map[string][]string{
				"index.html": {"custom template: Heading"},
			},
		},
		{
			name: "all targets",
			cwd:  "subdir",
			want: map[string][]string{
				"subdir/doc.html": {"<title>Title from the environment</title>"},
				"index.html":      {"custom template: Heading"},
			},
		},
		{
			name: "no target and no input files",
			args: []string{"-o", "other.html"},
			want: map[string][]string{"other.html": nil},
			// The output file is not written.
			wantErr: "required argument 'input' not provided",
		},
		{
			name: "input files instead of the target",
			cwd:  "subdir",
			args: []string{"-o", "doc.html", "other.md"},
			want: map[string][]string{
				"subdir/doc.html": {"<title>Other</title>"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, filepath.Join(root, "Martokfile"), martokfile)
			writeTestFile(t, filepath.Join(root, "subdir", "doc.md"), "# Heading\n\ntext\n")
			writeTestFile(t, filepath.Join(root, "subdir", "other.md"), "# Other\n")
			writeTestFile(t, filepath.Join(root, "templates", "page.gohtml"), "custom template: {{ .Title }}")
			t.Chdir(filepath.Join(root, tt.cwd))

			err := run(tt.args)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("run() error = %v, want %q", err, tt.wantErr)
				}
				for filename := range tt.want {
					if _, err := os.Stat(filepath.Join(root, filename)); err == nil {
						t.Errorf("run() wrote %s", filename)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for filename, wants := range tt.want {
				output, err := os.ReadFile(filepath.Join(root, filename))
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range wants {
					if !strings.Contains(string(output), want) {
						t.Errorf("%s = %q, want it to contain %q", filename, output, want)
					}
				}
			}
		})
	}
}

func TestServedPath(t *testing.T) {
	root := t.TempDir()
	tests := []struct {
		filename string
		want     string
		wantErr  bool
	}{
		{filename: root, want: "/"},
		{filename: filepath.Join(root, "sub dir"), want: "/sub dir"},
		{filename: filepath.Join(root, "sub", "page.html"), want: "/sub/page.html"},
		{filename: filepath.Join(root, ".."), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			got, err := servedPath(root, tt.filename)
			if (err != nil) != tt.wantErr {
				t.Fatalf("servedPath() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("servedPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunMake(t *testing.T) {
	t.Cleanup(resetFlags)
	const defaultMartokfile = "fresh.html: doc.md\n" +
		"stale.html: doc.md\n" +
		"missing.html: doc.md\n" +
		"templated.html: -m page.gohtml doc.md\n" +
		"sub/nested.html: ../doc.md\n"
	const old = "old output"

	tests := []struct {
		name        string
		martokfile  string
		cwd         string
		args        []string
		wantErr     string
		wantOld     []string
		wantNew     []string
		wantMissing []string
	}{
		{
			name:    "all targets build only outdated ones",
			wantOld: []string{"fresh.html", "sub/nested.html"},
			wantNew: []string{"stale.html", "missing.html", "templated.html"},
		},
		{
			name:    "a target given with -o is always built",
			args:    []string{"-o", "fresh.html"},
			wantOld: []string{"stale.html"},
			wantNew: []string{"fresh.html"},
		},
		{
			name:        "clean removes all targets",
			cwd:         "sub",
			args:        []string{"--clean"},
			wantOld:     []string{"other.html"},
			wantMissing: []string{"fresh.html", "stale.html", "missing.html", "templated.html", "sub/nested.html"},
		},
		{
			name:    "clean with further arguments",
			args:    []string{"--clean", "-o", "fresh.html"},
			wantErr: "--clean takes no further arguments",
			wantOld: []string{"fresh.html", "stale.html"},
		},
		{
			name:       "dependency cycle",
			martokfile: "a.pdf: b.html\nb.html: a.pdf\n",
			wantErr:    "dependency cycle at a.pdf",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, filepath.Join(root, "Martokfile"), cmp.Or(tt.martokfile, defaultMartokfile))
			// The source doc.md is older than fresh.html and nested.html and
			// newer than stale.html. The template is newer than templated.html.
			sourceTime := time.Now().Add(-24 * time.Hour)
			for filename, modified := range map[string]time.Time{
				"doc.md":          sourceTime,
				"page.gohtml":     sourceTime.Add(2 * time.Hour),
				"fresh.html":      sourceTime.Add(time.Hour),
				"sub/nested.html": sourceTime.Add(time.Hour),
				"stale.html":      sourceTime.Add(-time.Hour),
				"templated.html":  sourceTime.Add(time.Hour),
				"other.html":      sourceTime.Add(-time.Hour),
			} {
				content := old
				switch filename {
				case "doc.md":
					content = "# Heading\n"
				case "page.gohtml":
					content = "custom template: {{ .Title }}"
				}
				writeTestFile(t, filepath.Join(root, filename), content)
				if err := os.Chtimes(filepath.Join(root, filename), modified, modified); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Join(root, tt.cwd))

			err := run(tt.args)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("run() error = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			for _, filename := range tt.wantOld {
				if output, err := os.ReadFile(filepath.Join(root, filename)); err != nil || string(output) != old {
					t.Errorf("%s = %q, %v, want the old output", filename, output, err)
				}
			}
			for _, filename := range tt.wantNew {
				if output, err := os.ReadFile(filepath.Join(root, filename)); err != nil || !strings.Contains(string(output), "Heading") {
					t.Errorf("%s = %q, %v, want a new output", filename, output, err)
				}
			}
			for _, filename := range tt.wantMissing {
				if _, err := os.Stat(filepath.Join(root, filename)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s exists, want it removed (%v)", filename, err)
				}
			}
		})
	}
}

func TestRunCleanWithoutMartokfile(t *testing.T) {
	t.Cleanup(resetFlags)
	t.Chdir(t.TempDir())
	if err := run([]string{"--clean"}); err == nil || !strings.Contains(err.Error(), "--clean needs a Martokfile") {
		t.Errorf("run() error = %v, want that --clean needs a Martokfile", err)
	}
}

func TestApplyMetaTags(t *testing.T) {
	t.Cleanup(resetFlags)
	tests := []struct {
		name string
		meta map[string]string
		args []string
		// overlay are further arguments added to those of a target.
		overlay         []string
		wantAuthor      string
		wantAIGenerated bool
	}{
		{name: "no meta tags"},
		{name: "author", meta: map[string]string{"author": "Erika"}, wantAuthor: "Erika"},
		{name: "author flag wins", meta: map[string]string{"author": "Erika"}, args: []string{"-a", "Max"}, wantAuthor: "Max"},
		{name: "true", meta: map[string]string{"ai-generated": "true"}, wantAIGenerated: true},
		{name: "all", meta: map[string]string{"ai-generated": "all"}, wantAIGenerated: true},
		{name: "partially", meta: map[string]string{"ai-generated": "Partially"}, wantAIGenerated: true},
		{name: "false", meta: map[string]string{"ai-generated": "false"}},
		{name: "flag wins", meta: map[string]string{"ai-generated": "false"}, args: []string{"--ai-generated"}, wantAIGenerated: true},
		{name: "negated flag wins", meta: map[string]string{"ai-generated": "true"}, args: []string{"--no-ai-generated"}},
		{
			name:    "negated flag of a target wins",
			meta:    map[string]string{"ai-generated": "true"},
			args:    []string{"--no-ai-generated"},
			overlay: []string{"-t", "Title"},
		},
		{
			name:    "negated flag added to a target wins",
			meta:    map[string]string{"ai-generated": "true"},
			args:    []string{"--ai-generated"},
			overlay: []string{"--no-ai-generated"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := parseArgs(tt.args, true); err != nil {
				t.Fatal(err)
			}
			if err := parseArgs(tt.overlay, false); err != nil {
				t.Fatal(err)
			}
			applyMetaTags(tt.meta)
			if document.Author != tt.wantAuthor {
				t.Errorf("author = %q, want %q", document.Author, tt.wantAuthor)
			}
			if document.AIGenerated != tt.wantAIGenerated {
				t.Errorf("AI generated = %v, want %v", document.AIGenerated, tt.wantAIGenerated)
			}
		})
	}
}

// TestRunMetaTags prints with a real browser and is skipped without one.
func TestRunMetaTags(t *testing.T) {
	t.Cleanup(resetFlags)
	t.Chdir(t.TempDir())
	writeTestFile(t, "page.html", `<!DOCTYPE html><html><head><meta charset="UTF-8">`+
		`<!-- <meta name="author" content="Comment"> -->`+
		`<meta name="Author" content=" Erika &amp; Max Müller "><meta name="author" content="Second">`+
		`<meta name="ai-generated" content="partially"></head><body><p>text</p></body></html>`)
	writeTestFile(t, "plain.html", "<p>text</p>")

	tests := []struct {
		input           string
		wantAuthor      string
		wantAIGenerated bool
	}{
		{input: "page.html", wantAuthor: "Erika & Max Müller", wantAIGenerated: true},
		{input: "plain.html", wantAuthor: fileOwners([]string{"plain.html"})},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			err := run([]string{tt.input})
			if errors.Is(err, exec.ErrNotFound) {
				t.Skipf("no browser found: %v", err)
			}
			if err != nil {
				t.Fatal(err)
			}
			if document.Author != tt.wantAuthor {
				t.Errorf("author = %q, want %q", document.Author, tt.wantAuthor)
			}
			if document.AIGenerated != tt.wantAIGenerated {
				t.Errorf("AI generated = %v, want %v", document.AIGenerated, tt.wantAIGenerated)
			}
		})
	}
}

// TestRunDependencies prints with a real browser and is skipped without one.
func TestRunDependencies(t *testing.T) {
	t.Cleanup(resetFlags)
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "Martokfile"), "doc.pdf: doc.html\ndoc.html: doc.md\n")
	writeTestFile(t, filepath.Join(root, "doc.md"), "# Heading\n")
	t.Chdir(root)
	past := time.Now().Add(-time.Hour)
	setTime := func(filename string, modified time.Time) {
		t.Helper()
		if err := os.Chtimes(filename, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	modTime := func(filename string) time.Time {
		t.Helper()
		info, err := os.Stat(filename)
		if err != nil {
			t.Fatal(err)
		}
		return info.ModTime()
	}
	setTime("doc.md", past)

	steps := []struct {
		name          string
		prepare       func()
		args          []string
		wantHTMLBuilt bool
	}{
		{
			name:          "missing dependency is built first",
			args:          []string{"-o", "doc.pdf"},
			wantHTMLBuilt: true,
		},
		{
			name: "up to date dependency is kept",
			prepare: func() {
				writeTestFile(t, "doc.html", "<p>kept</p>")
				setTime("doc.html", past.Add(time.Minute))
			},
			args: []string{"-o", "doc.pdf"},
		},
		{
			name:          "outdated dependency is built",
			prepare:       func() { setTime("doc.md", time.Now()) },
			wantHTMLBuilt: true,
		},
	}
	for _, step := range steps {
		if step.prepare != nil {
			step.prepare()
		}
		if _, err := os.Stat("doc.pdf"); err == nil {
			setTime("doc.pdf", past.Add(-time.Hour))
		}
		err := run(step.args)
		if errors.Is(err, exec.ErrNotFound) {
			t.Skipf("no browser found: %v", err)
		}
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		html, err := os.ReadFile("doc.html")
		if err != nil {
			t.Fatal(err)
		}
		if built := !strings.Contains(string(html), "kept"); built != step.wantHTMLBuilt {
			t.Errorf("%s: doc.html built = %v, want %v", step.name, built, step.wantHTMLBuilt)
		}
		if !modTime("doc.pdf").After(past) {
			t.Errorf("%s: doc.pdf was not built", step.name)
		}
	}
}
