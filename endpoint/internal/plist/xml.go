package plist

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

func parseXML(data []byte) (any, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local != "plist" {
				return nil, fmt.Errorf("plist: unexpected root element %q", t.Name.Local)
			}
			v, err := xmlChild(d, 0)
			if err != nil {
				return nil, err
			}
			if err := xmlEnd(d, "plist"); err != nil {
				return nil, err
			}
			return v, nil
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return nil, errors.New("plist: text before the root element")
			}
		}
	}
}

// next returns the next token that is not whitespace, a comment or a
// processing instruction.
func xmlNext(d *xml.Decoder) (xml.Token, error) {
	for {
		tok, err := d.Token()
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, fmt.Errorf("plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return nil, errors.New("plist: unexpected text")
			}
		case xml.Comment, xml.ProcInst, xml.Directive:
		default:
			return tok, nil
		}
	}
}

func xmlEnd(d *xml.Decoder, name string) error {
	tok, err := xmlNext(d)
	if err != nil {
		return err
	}
	if e, ok := tok.(xml.EndElement); !ok || e.Name.Local != name {
		return fmt.Errorf("plist: expected end of %s", name)
	}
	return nil
}

// xmlChild reads the next value element.
func xmlChild(d *xml.Decoder, depth int) (any, error) {
	tok, err := xmlNext(d)
	if err != nil {
		return nil, err
	}
	st, ok := tok.(xml.StartElement)
	if !ok {
		return nil, errors.New("plist: expected a value")
	}
	return xmlValue(d, st, depth)
}

func xmlText(d *xml.Decoder, name string) (string, error) {
	var sb strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return "", fmt.Errorf("plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.CharData:
			sb.Write(t)
		case xml.EndElement:
			if t.Name.Local != name {
				return "", fmt.Errorf("plist: mismatched end of %s", name)
			}
			return sb.String(), nil
		case xml.StartElement:
			return "", fmt.Errorf("plist: element inside %s", name)
		}
	}
}

func xmlValue(d *xml.Decoder, st xml.StartElement, depth int) (any, error) {
	name := st.Name.Local
	switch name {
	case "dict":
		if depth >= maxDepth {
			return nil, errDepth
		}
		m := map[string]any{}
		for {
			tok, err := xmlNext(d)
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.EndElement:
				if t.Name.Local != "dict" {
					return nil, errors.New("plist: mismatched end of dict")
				}
				return m, nil
			case xml.StartElement:
				if t.Name.Local != "key" {
					return nil, errors.New("plist: dict entry without a key")
				}
				k, err := xmlText(d, "key")
				if err != nil {
					return nil, err
				}
				if _, dup := m[k]; dup {
					return nil, errors.New("plist: duplicate dict key")
				}
				v, err := xmlChild(d, depth+1)
				if err != nil {
					return nil, err
				}
				m[k] = v
			}
		}
	case "array":
		if depth >= maxDepth {
			return nil, errDepth
		}
		out := []any{}
		for {
			tok, err := xmlNext(d)
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.EndElement:
				if t.Name.Local != "array" {
					return nil, errors.New("plist: mismatched end of array")
				}
				return out, nil
			case xml.StartElement:
				v, err := xmlValue(d, t, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
		}
	case "true", "false":
		s, err := xmlText(d, name)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(s) != "" {
			return nil, fmt.Errorf("plist: <%s> must be empty", name)
		}
		return name == "true", nil
	case "string":
		return xmlText(d, name)
	case "integer", "real", "date", "data":
		s, err := xmlText(d, name)
		if err != nil {
			return nil, err
		}
		s = strings.TrimSpace(s)
		switch name {
		case "integer":
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("plist: bad integer: %w", err)
			}
			return n, nil
		case "real":
			f, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("plist: bad real: %w", err)
			}
			return f, nil
		case "date":
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				return nil, fmt.Errorf("plist: bad date: %w", err)
			}
			return t, nil
		default:
			b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
			if err != nil {
				return nil, fmt.Errorf("plist: bad data: %w", err)
			}
			return b, nil
		}
	}
	return nil, fmt.Errorf("plist: unsupported element %q", name)
}
