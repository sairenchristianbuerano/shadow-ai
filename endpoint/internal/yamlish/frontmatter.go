package yamlish

import "bytes"

// Frontmatter returns the leading "---" block of a Markdown file, without the
// fences and never the body. The file must start with "---" and a line end;
// the block ends at the first line that is "---" or "...". With no closing
// line ok is false. The returned slice shares data and keeps its line ends.
func Frontmatter(data []byte) (fm []byte, ok bool) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	first, pos, found := nextLine(data, 0)
	if !found || string(bytes.TrimRight(first, " \t")) != "---" {
		return nil, false
	}
	start := pos
	for pos < len(data) {
		l, next, _ := nextLine(data, pos)
		t := string(bytes.TrimRight(l, " \t"))
		if t == "---" || t == "..." {
			return data[start:pos], true
		}
		pos = next
	}
	return nil, false
}

// nextLine returns the line at pos without its line end, the start of the
// next line, and whether the line ended with a newline.
func nextLine(data []byte, pos int) (line []byte, next int, terminated bool) {
	i := bytes.IndexByte(data[pos:], '\n')
	if i < 0 {
		return bytes.TrimSuffix(data[pos:], []byte("\r")), len(data), false
	}
	return bytes.TrimSuffix(data[pos:pos+i], []byte("\r")), pos + i + 1, true
}
