// Package frontmatter splits and joins YAML front matter in Markdown files.
package frontmatter

import "bytes"

const delimiter = "---"

// bom is the UTF-8 byte order mark. Some editors write it before the first
// line, and it must not hide the opening delimiter.
var bom = []byte("\uFEFF")

// Split returns the YAML header and the body of a document that starts with a
// front matter block. The header excludes the delimiter lines, and a single
// blank line after the closing delimiter is treated as a separator, not body.
// A leading UTF-8 BOM is ignored. When the document has no front matter, ok is
// false and body is the whole content without the BOM.
func Split(content []byte) (header, body []byte, ok bool) {
	content = bytes.TrimPrefix(content, bom)
	first, rest, _, ok := cutLine(content)
	if !ok || string(first) != delimiter {
		return nil, content, false
	}
	headerStart := len(content) - len(rest)
	for {
		line, next, n, ok := cutLine(rest)
		if !ok {
			// A closing delimiter on the final line without a trailing newline
			// still counts, and leaves an empty body.
			if string(rest) == delimiter {
				return content[headerStart : len(content)-len(rest)], nil, true
			}
			return nil, content, false
		}
		if string(line) == delimiter {
			return content[headerStart : len(content)-len(rest)], skipBlankLine(next), true
		}
		rest = rest[n:]
	}
}

// Opens reports whether content starts with a front matter delimiter, whether
// or not a closing delimiter follows. Split ignores a leading UTF-8 BOM, so
// this does too; otherwise a BOM-prefixed block would look malformed. A second
// delimiter must never be prepended to a file this reports true for.
func Opens(content []byte) bool {
	text := bytes.TrimPrefix(content, bom)
	return bytes.Equal(text, []byte(delimiter)) ||
		bytes.HasPrefix(text, []byte(delimiter+"\n")) ||
		bytes.HasPrefix(text, []byte(delimiter+"\r\n"))
}

// skipBlankLine drops one empty line, in LF or CRLF form. It is the separator
// Join writes between the front matter and the body.
func skipBlankLine(body []byte) []byte {
	switch {
	case len(body) >= 2 && body[0] == '\r' && body[1] == '\n':
		return body[2:]
	case len(body) >= 1 && body[0] == '\n':
		return body[1:]
	}
	return body
}

// Join renders a document from a YAML header and a body. The header must not
// include delimiter lines; a trailing newline is added when missing. A blank
// line separates the front matter from the body, which is what the Markdown
// linter expects.
func Join(header, body []byte) []byte {
	var buf bytes.Buffer
	buf.WriteString(delimiter + "\n")
	buf.Write(header)
	if len(header) > 0 && !bytes.HasSuffix(header, []byte("\n")) {
		buf.WriteByte('\n')
	}
	buf.WriteString(delimiter + "\n")
	if !bytes.HasPrefix(body, []byte("\n")) {
		buf.WriteByte('\n')
	}
	buf.Write(body)
	return buf.Bytes()
}

// cutLine splits off the first line. n counts the consumed bytes, including
// the newline. When no newline is present, ok is false.
func cutLine(b []byte) (line, rest []byte, n int, ok bool) {
	i := bytes.IndexByte(b, '\n')
	if i < 0 {
		return nil, nil, 0, false
	}
	line = b[:i]
	if len(line) > 0 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	return line, b[i+1:], i + 1, true
}
