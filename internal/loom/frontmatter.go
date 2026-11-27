package loom

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

// splitFrontmatter splits a markdown file into its YAML frontmatter and body.
// The file must start with a "---" line; the frontmatter ends at the next "---" line.
// The body is returned byte-for-byte.
func splitFrontmatter(data []byte) (fm, body string, err error) {
	s := string(data)
	var rest string
	switch {
	case strings.HasPrefix(s, "---\n"):
		rest = s[4:]
	case strings.HasPrefix(s, "---\r\n"):
		rest = s[5:]
	default:
		return "", "", errors.New("missing frontmatter: file must start with a '---' line")
	}
	pos := 0
	for {
		nl := strings.IndexByte(rest[pos:], '\n')
		line, next := rest[pos:], len(rest)
		if nl >= 0 {
			line, next = rest[pos:pos+nl], pos+nl+1
		}
		if strings.TrimRight(line, "\r") == "---" {
			return rest[:pos], rest[next:], nil
		}
		if nl < 0 {
			return "", "", errors.New("unterminated frontmatter: missing closing '---' line")
		}
		pos = next
	}
}

// decodeStrict decodes YAML rejecting unknown fields, so typos in hand-edited
// files are reported instead of silently dropped on the next save.
func decodeStrict(src string, v any) error {
	dec := yaml.NewDecoder(strings.NewReader(src))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// EncodeYAML marshals v with 2-space indentation.
func EncodeYAML(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func renderDoc(fm any, body string) ([]byte, error) {
	out, err := EncodeYAML(fm)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("---\n")
	if string(out) != "{}\n" {
		b.Write(out)
	}
	b.WriteString("---\n")
	b.WriteString(body)
	return b.Bytes(), nil
}

// ParseNode parses a node file. id and path are taken from the file location.
func ParseNode(id, path string, data []byte) (*Node, error) {
	fm, body, err := splitFrontmatter(data)
	if err != nil {
		return nil, err
	}
	n := &Node{}
	if err := decodeStrict(fm, n); err != nil {
		return nil, fmt.Errorf("invalid frontmatter: %w", err)
	}
	n.ID, n.Path, n.Body = id, path, body
	return n, nil
}

// Marshal renders the node with canonical frontmatter and its body unchanged.
func (n *Node) Marshal() ([]byte, error) { return renderDoc(n, n.Body) }

// ParseRequirement parses a requirement file.
func ParseRequirement(id, path string, data []byte) (*Requirement, error) {
	fm, body, err := splitFrontmatter(data)
	if err != nil {
		return nil, err
	}
	r := &Requirement{}
	if err := decodeStrict(fm, r); err != nil {
		return nil, fmt.Errorf("invalid frontmatter: %w", err)
	}
	r.ID, r.Path, r.Body = id, path, body
	return r, nil
}

// Marshal renders the requirement file.
func (r *Requirement) Marshal() ([]byte, error) { return renderDoc(r, r.Body) }

// BodyFromText turns free text into a file body: a blank line after the
// frontmatter and a trailing newline.
func BodyFromText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	return "\n" + text + "\n"
}
