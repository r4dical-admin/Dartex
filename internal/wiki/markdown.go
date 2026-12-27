package wiki

import (
	"bytes"
	"io"
	"net/url"
	"path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID()))

// RenderMarkdown renders operator-authored content with raw HTML disabled.
// Local Markdown links resolve against this revision's asset catalog.
func (s Snapshot) RenderMarkdown(w io.Writer, source []byte, file, revision string) error {
	if bytes.HasPrefix(source, []byte("---\n")) {
		if end := bytes.Index(source[4:], []byte("\n---\n")); end != -1 {
			source = source[4+end+5:]
		}
	}
	root := markdown.Parser().Parse(text.NewReader(source))
	var images []*ast.Image
	ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Image:
			images = append(images, n)
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			n.Destination = []byte(s.markdownURL(string(n.Destination), file, revision))
		}
		return ast.WalkContinue, nil
	})
	for _, image := range images {
		image.Parent().ReplaceChild(image.Parent(), image, ast.NewString(image.Text(source)))
	}
	return markdown.Renderer().Render(w, source, root)
}

func (s Snapshot) markdownURL(destination, file, revision string) string {
	u, err := url.Parse(destination)
	if err != nil {
		return ""
	}
	if u.Scheme == "https" || u.Scheme == "http" {
		if u.Host != "" {
			return u.String()
		}
		return ""
	}
	if u.Scheme != "" || u.Host != "" || !strings.HasSuffix(u.Path, ".md") {
		return ""
	}
	target := strings.TrimSuffix(path.Join(path.Dir(file), u.Path), ".md")
	if target == "index" {
		target = "overview"
	}
	if _, exists := s.Pages[target]; !exists {
		return ""
	}
	href := "#wiki/" + s.Environment.ID
	if target != "overview" {
		href += "/" + target
	}
	if revision != "" {
		href += "?rev=" + url.QueryEscape(revision)
	}
	return href
}
