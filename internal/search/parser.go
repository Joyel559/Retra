package search

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

func ExtractTextHTML(raw []byte) string {
	node, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return ""
	}
	var out []string
	walkText(node, &out)
	clean := strings.Join(out, " ")
	clean = strings.Join(strings.Fields(clean), " ")
	return clean
}

func walkText(n *html.Node, out *[]string) {
	if n == nil {
		return
	}
	if n.Type == html.ElementNode {
		switch n.Data {
		case "script", "style", "noscript", "svg", "nav", "footer", "header":
			return
		}
	}
	if n.Type == html.TextNode {
		t := strings.TrimSpace(n.Data)
		if t != "" {
			*out = append(*out, t)
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walkText(c, out)
	}
}

func ToMarkdownSnippet(text string, limit int) string {
	if limit <= 0 {
		limit = 600
	}
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "..."
}
