# Martok

Markdown to HTML and PDF converter

## Installation

```bash
go install github.com/lehrcode/martok@latest
```

## Usage

```bash
martok -o output.html -t "Title" -a "Christian Winkler" -e lang=de input1.md input2.md
```

Multiple Markdown files are converted into one document. The arguments of
recurring calls can be kept in a [Martokfile](#martokfile).

| Flag                    | Description                                                               | Default                                                                                 |
|-------------------------|---------------------------------------------------------------------------|-----------------------------------------------------------------------------------------|
| `-o`, `--output`        | filename of the document                                                  | name of the first input file with `.html` or `.pdf`                                     |
| `-f`, `--format`        | output format, `html` or `pdf`                                            | `pdf` for an output filename with `.pdf`, else `html`                                   |
| `--pdf-margin`          | page margins of the PDF in inches                                         | `0.4`                                                                                   |
| `--pdf-outline`         | generate PDF with outline                                                 | off                                                                                     |
| `-t`, `--title`         | title of the document                                                     | first heading of the Markdown files                                                     |
| `-a`, `--author`        | author of the document                                                    | meta tag of an HTML input file, else full names or usernames of the input files' owners |
| `--ai-generated`        | mark the document as AI generated                                         | meta tag of an HTML input file, else off                                                |
| `-s`, `--stylesheet`    | URI of a stylesheet used instead of the embedded styles (repeatable)      | embedded styles                                                                         |
| `-j`, `--script-module` | URI of a JavaScript module loaded at the end of the document (repeatable) | none                                                                                    |
| `-e`, `--variable`      | extra template variable as `name=value` (repeatable)                      | none                                                                                    |
| `-m`, `--template`      | filename of a Go HTML template used instead of the embedded template      | embedded template                                                                       |
| `--clean`               | remove all output files of the [Martokfile](#martokfile)                  | off                                                                                     |

The embedded template uses the variables `lang` (language of the document,
`en` if not set) and `icon` (URI of the favicon).

A template also gets the author as `.Author`, the most recent modification
time of the input files as `.LastModified`, the page margins of the PDF in
inches as `.PDFMargin` and `--ai-generated` as `.AIGenerated`. The function
`aiGeneratedImage` returns an "AI generated" image as a data URI.

### PDF

The document is converted to PDF if the output filename ends with `.pdf` or
with `--format pdf`. The PDF is printed by a headless Chrome, so Google Chrome,
Chromium or Microsoft Edge has to be installed.

```bash
martok -o output.pdf --toc --pdf-margin 0.8 input1.md input2.md
martok --format pdf input.md
```

A single HTML file given instead of Markdown files is printed to PDF as it is:

```bash
martok page.html
```

The author and the "AI generated" mark in the footer are taken from the meta
tags of the HTML file if `--author` and `--ai-generated` are not given. The
document is marked as AI generated if the content of `ai-generated` is `true`,
`all` or `partially`; `--no-ai-generated` ignores the meta tag. Without a meta
tag `author`, the author is the owner of the file.

```html
<meta name="author" content="Christian Winkler">
<meta name="ai-generated" content="partially">
```

While printing, the document is served by a temporary web server on a free port
that is only reachable from the local machine. It also serves the files of the
directories of the input files, so that relative URIs of embedded files like
images work. With input files from several directories a file is taken from the
first directory that contains it.

If a [Martokfile](#martokfile) is found, its directory is the root of the web
server instead. The Markdown document is served in the directory of the output
file and an HTML input file at its own path, so relative URIs like
`../styles/theme.css` resolve as they do for an HTML output file. Files outside
the directory of the Martokfile cannot be served.

`--pdf-outline` embeds the headings of the document as the outline (bookmarks)
of the PDF. `--pdf-margin` sets all four page margins. The paper size is A4
unless a stylesheet sets another one, for example `@page { size: letter }`.

The header and the footer of the pages are the templates `page-header` and
`page-footer` of the HTML template. The embedded template has an empty header
and a footer with the author on the left, the page number and the number of
pages in the middle and the date of the last modification of the input files on
the right. With `--ai-generated` an "AI generated" image is printed in front of
the author. A template given with `--template` gets a header or footer by
defining it, without it the PDF has none:

```gotemplate
{{ define "page-footer" -}}
    <div style="width: 100%; font-size: 8pt; text-align: center">
        {{ .Author }} – <span class="pageNumber"></span> – {{ .LastModified.Format "2006-01-02" }}
    </div>
{{- end }}
```

Chrome renders the header and the footer separately from the document: the
stylesheets of the document do not apply to them, so they need their own styles
including a font size, and images have to be data URIs. Elements with the
classes `pageNumber`, `totalPages`, `title`, `date` and `url` are filled in by
Chrome. They are printed in the top and bottom margin over the full width of
the page and are cut off if `--pdf-margin` is too small.

### Diagrams

Fenced code blocks with the language `mermaid` or `plantuml` are rendered as
diagrams by the browser, so neither MermaidJS nor PlantUML has to be installed.

````markdown
```plantuml
@startuml
Bob -> Alice : hello
@enduml
```
````

| Flag                    | Environment variable         | Description                       | Default                                                                |
|-------------------------|------------------------------|-----------------------------------|------------------------------------------------------------------------|
| `--mermaid-module-url`  | `MARTOK_MERMAID_MODULE_URL`  | URL of the MermaidJS module       | `https://cdn.jsdelivr.net/npm/mermaid@latest/dist/mermaid.esm.min.mjs` |
| `--plantuml-url-prefix` | `MARTOK_PLANTUML_URL_PREFIX` | URL prefix of the PlantUML server | `https://www.plantuml.com/plantuml/svg/`                               |

The environment variable is only used if the flag is not given, so the flag
takes precedence. An empty environment variable is ignored. Both flags use the
default if they are set to `""`, even if the environment variable is set.

A [MermaidJS](https://mermaid.js.org/) diagram is rendered by the MermaidJS
module, which the document imports from `--mermaid-module-url`.

A [PlantUML](https://plantuml.com/) diagram is embedded as an image: its source
is encoded with the [PlantUML text encoding](https://plantuml.com/text-encoding)
and appended to `--plantuml-url-prefix`, which gets a `/` at the end if it has
none. The source of the diagram is therefore sent to the PlantUML server as
part of the URL. Point the flag to a self-hosted PlantUML server if the
diagrams must not be sent to the public one, or to another output format:

```bash
martok --plantuml-url-prefix http://localhost:8080/png/ input.md
```

or, for all calls in the current shell:

```bash
export MARTOK_PLANTUML_URL_PREFIX=http://localhost:8080/png/
```

### Heading ids

Headings get GitHub-style ids that are restricted to ASCII characters: the text
is lowercased, spaces become hyphens and everything except `a-z`, `0-9`, `_`
and `-` is removed. German umlauts are transliterated (`## Über uns` gets
`id="ueber-uns"`, `ß` becomes `ss`). The ids are unique across all Markdown
files of a document: repeated headings get a numeric suffix (`ueber-uns-1`).

### Table of contents

`--toc` puts a table of contents with links to all headings at the beginning of
the HTML document. With multiple Markdown files it covers the headings of all
files.

```bash
martok --toc --toc-title "Inhalt" --toc-min-depth 2 --toc-max-depth 3 input1.md input2.md
```

| Flag              | Description                                         | Default    |
|-------------------|-----------------------------------------------------|------------|
| `--toc`           | generate the table of contents and the PDF outline  | off        |
| `--toc-title`     | title of the table of contents (`""` for no title)  | `Contents` |
| `--toc-min-depth` | minimum heading level included (`0` = no limit)     | `0`        |
| `--toc-max-depth` | maximum heading level included (`0` = no limit)     | `0`        |

The table of contents is rendered as `<nav class="toc">` containing the title
(`<h1 id="toc-title">`) and nested lists (`<ul id="toc-list">`).

### Martokfile

The arguments of recurring calls can be kept in a file `Martokfile` or
`martokfile`. Martok looks for it in the current directory and then in the
parent directories, the nearest one is used.

```
# Documents of the project
handbook.pdf: --toc -a "Christian Winkler" -s styles/theme.css intro.md usage.md
subdir/mydoc.pdf: -s "../styles/theme.css" -a "${AUTHOR}" myfile.md
subdir/mydoc.html: -s ../styles/theme.css myfile.md
```

Empty lines, lines with white space only and lines starting with `#` (after
optional white space) are ignored. Every other line has the filename of an
output file relative to the directory of the Martokfile, a colon and the
arguments of `martok` up to the end of the line. Arguments are separated by
white space, text in double or single quotes is one argument. A backslash has
no special meaning. Environment variables like `${AUTHOR}` or `$AUTHOR` are
expanded before the line is split into arguments, so put them in quotes if
their value may contain white space.

The arguments are relative to the directory of the output file: the line
`subdir/mydoc.pdf` above is built as if `martok -o mydoc.pdf -s
"../styles/theme.css" -a "${AUTHOR}" myfile.md` was called in `subdir/`.

`martok` without arguments builds the output files of the Martokfile one after
the other, but only those that are missing or older than one of their source
files. The source files are the input files and the template (`-m`). The web
server and the browser for PDF files are started only once.

```bash
martok
```

`martok -o` with the output file of a line and without input files uses the
arguments of that line. The output filename is relative to the current
directory, so these calls build the same file:

```bash
cd subdir && martok -o mydoc.pdf
martok -o subdir/mydoc.pdf
```

Further arguments are added to those of the line: flags like `--title` or
`--pdf-margin` replace the value of the line, `-s`, `-j` and `-e` add values.
Their filenames are relative to the current directory.

```bash
martok -o subdir/mydoc.pdf --pdf-margin 0.8 -s print.css
```

A target given with `-o` is always built, even if it is up to date.

A source file that is the output file of another line is built first, if it is
missing or outdated. Here `martok -o myfile.pdf` builds `myfile.html` first if
it is missing or older than `file1.md` or `file2.md`, and then prints it to
`myfile.pdf`:

```
myfile.pdf: myfile.html
myfile.html: file1.md file2.md
```

Lines that depend on each other in a cycle are an error.

With input files on the command line or with an output file that is not in the
Martokfile, `martok` works as without a Martokfile, except for the root of the
web server for [PDF](#pdf) files. Input files on the command line are not built
from the Martokfile.

`martok --clean` removes the output files of all lines of the Martokfile. It
takes no further arguments and fails without a Martokfile.

#### Syntax highlighting

The folder [`vscode`](vscode) has a TextMate grammar for Martokfiles, packaged
as a VSCode extension. VSCode installs it as an extension:

```bash
cd vscode
npx @vscode/vsce package
code --install-extension martokfile-0.1.0.vsix
```

The JetBrains IDEs import the same folder in *Settings → Editor → TextMate
Bundles*.

## License

[MIT](LICENSE)
