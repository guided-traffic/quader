package tools

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// fillPath fills a read's path: {name} takes the argument of that name, escaped as one segment; the other arguments are the query,
// an array repeating its name.
func fillPath(pattern string, args map[string]any) (string, error) {
	q := url.Values{}
	used := map[string]bool{}
	var b strings.Builder
	rest := pattern
	for {
		i := strings.IndexByte(rest, '{')
		if i < 0 {
			b.WriteString(rest)
			break
		}
		j := strings.IndexByte(rest[i:], '}')
		if j < 0 {
			return "", errors.New("the operation's path is malformed")
		}
		name := rest[i+1 : i+j]
		v, ok := scalar(args[name])
		if !ok || v == "" {
			return "", errors.New("the argument " + name + " is required")
		}
		b.WriteString(rest[:i])
		b.WriteString(url.PathEscape(v))
		used[name] = true
		rest = rest[i+j+1:]
	}
	for k, v := range args {
		if used[k] {
			continue
		}
		if list, ok := v.([]any); ok {
			for _, e := range list {
				s, ok := scalar(e)
				if !ok {
					return "", errors.New("the argument " + k + " holds a value that is not a string, a number or a boolean")
				}
				q.Add(k, s)
			}
			continue
		}
		s, ok := scalar(v)
		if !ok {
			return "", errors.New("the argument " + k + " is not a string, a number or a boolean")
		}
		q.Set(k, s)
	}
	if len(q) > 0 {
		return b.String() + "?" + q.Encode(), nil
	}
	return b.String(), nil
}

func scalar(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case bool:
		return strconv.FormatBool(x), true
	case json.Number:
		return x.String(), true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	}
	return "", false
}
