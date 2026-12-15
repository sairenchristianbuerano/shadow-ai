package parts

// MergeFiles merges settings documents in order. Objects merge recursively,
// lists are combined (later after earlier) and any other later value replaces
// the earlier one. The inputs are not changed.
func MergeFiles(docs []map[string]any) map[string]any {
	out := map[string]any{}
	for _, d := range docs {
		mergeInto(out, d)
	}
	return out
}

func mergeInto(dst, src map[string]any) {
	for k, sv := range src {
		dv, has := dst[k]
		if !has {
			dst[k] = clone(sv)
			continue
		}
		switch s := sv.(type) {
		case map[string]any:
			if d, ok := dv.(map[string]any); ok {
				mergeInto(d, s)
				continue
			}
		case []any:
			if d, ok := dv.([]any); ok {
				for _, e := range s {
					d = append(d, clone(e))
				}
				dst[k] = d
				continue
			}
		}
		dst[k] = clone(sv)
	}
}

func clone(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, e := range t {
			m[k] = clone(e)
		}
		return m
	case []any:
		l := make([]any, len(t))
		for i, e := range t {
			l[i] = clone(e)
		}
		return l
	}
	return v
}
