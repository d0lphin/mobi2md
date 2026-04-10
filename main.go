package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/d0lphin/mobi2md/mobi"
)

var version = "0.1.0"

func main() {
	output := flag.String("output", "", "output file path (default: input with .md extension)")
	toStdout := flag.Bool("stdout", false, "write to stdout")
	meta := flag.Bool("meta", false, "include YAML frontmatter with metadata")
	rawHTML := flag.Bool("raw-html", false, "output extracted HTML instead of Markdown")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: mobi2md [flags] <input.mobi>\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Printf("mobi2md v%s\n", version)
		os.Exit(0)
	}

	args := flag.Args()
	if len(args) != 1 {
		flag.Usage()
		os.Exit(1)
	}
	inputPath := args[0]

	f, err := os.Open(inputPath)
	if err != nil {
		fatal("opening file: %v", err)
	}
	defer f.Close()

	book, err := mobi.Open(f)
	if err != nil {
		fatal("%v", err)
	}

	var result string
	if *rawHTML {
		result = book.HTML
	} else {
		md, err := convertHTMLToMarkdown(book.HTML)
		if err != nil {
			fatal("converting HTML to Markdown: %v", err)
		}
		result = md
	}

	if *meta {
		result = buildFrontmatter(book) + result
	}

	if *toStdout {
		fmt.Print(result)
		return
	}

	outPath := *output
	if outPath == "" {
		outPath = strings.TrimSuffix(inputPath, filepath.Ext(inputPath)) + ".md"
	}
	if err := os.WriteFile(outPath, []byte(result), 0644); err != nil {
		fatal("writing output: %v", err)
	}
	fmt.Fprintf(os.Stderr, "Wrote %s\n", outPath)
}

var mobiBlockquoteOpen = regexp.MustCompile(`<blockquote[^>]*>`)

func convertHTMLToMarkdown(html string) (string, error) {
	// Pre-process: convert MOBI page breaks to <hr>.
	html = strings.ReplaceAll(html, "<mbp:pagebreak></mbp:pagebreak>", "<hr>")
	html = strings.ReplaceAll(html, "<mbp:pagebreak/>", "<hr>")
	html = strings.ReplaceAll(html, "<mbp:pagebreak />", "<hr>")
	// MOBI uses <blockquote> for layout indentation, not semantic quoting.
	// Replace with <div> to avoid spurious Markdown blockquote markers.
	html = mobiBlockquoteOpen.ReplaceAllString(html, "<div>")
	html = strings.ReplaceAll(html, "</blockquote>", "</div>")

	md, err := htmltomarkdown.ConvertString(html)
	if err != nil {
		return "", err
	}

	md = postProcess(md)
	return md, nil
}

var (
	multipleBlankLines = regexp.MustCompile(`\n{4,}`)
	emptyLinks         = regexp.MustCompile(`\[([^\]]*)\]\(\)`)
	standaloneBreaks   = regexp.MustCompile(`(?m)^\\\s*$`)
)

func postProcess(md string) string {
	// Convert empty-href links to plain text (includes bare []() anchors).
	md = emptyLinks.ReplaceAllString(md, "$1")
	// Replace standalone "\" lines (from <br> tags between paragraphs) with blank lines.
	md = standaloneBreaks.ReplaceAllString(md, "")
	// Collapse 4+ newlines (3+ blank lines) into 2 blank lines.
	md = multipleBlankLines.ReplaceAllString(md, "\n\n\n")
	// Trim trailing whitespace from each line.
	lines := strings.Split(md, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	md = strings.Join(lines, "\n")
	// Ensure single trailing newline.
	md = strings.TrimRight(md, "\n") + "\n"
	return md
}

func buildFrontmatter(book *mobi.Book) string {
	var b strings.Builder
	b.WriteString("---\n")
	if book.Title != "" {
		b.WriteString(fmt.Sprintf("title: %q\n", book.Title))
	}
	if book.Author != "" {
		b.WriteString(fmt.Sprintf("author: %q\n", book.Author))
	}
	if book.Publisher != "" {
		b.WriteString(fmt.Sprintf("publisher: %q\n", book.Publisher))
	}
	if book.ISBN != "" {
		b.WriteString(fmt.Sprintf("isbn: %q\n", book.ISBN))
	}
	b.WriteString("---\n\n")
	return b.String()
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "mobi2md: "+format+"\n", args...)
	os.Exit(1)
}
