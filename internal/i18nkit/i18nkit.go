// Package i18nkit is the app's messages: catalogs embedded from
// locales/*.yaml, one lookup by key with {name} interpolation, and the
// language the shell shows, which the user picks. A message missing in
// one language falls back to English, then to the key.
package i18nkit

import (
	"embed"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

//go:embed locales/*.yaml
var files embed.FS

var (
	mu       sync.RWMutex
	catalogs = map[string]map[string]string{}
)

func init() {
	entries, _ := files.ReadDir("locales")
	for _, e := range entries {
		data, err := files.ReadFile("locales/" + e.Name())
		if err != nil {
			continue
		}
		var m map[string]string
		if err := yaml.Unmarshal(data, &m); err != nil {
			continue
		}
		lang := strings.TrimSuffix(strings.TrimSuffix(e.Name(), ".yaml"), ".yml")
		mu.Lock()
		catalogs[lang] = m
		mu.Unlock()
	}
}

// Languages is the languages with a catalog, sorted.
func Languages() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(catalogs))
	for l := range catalogs {
		out = append(out, l)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// T renders key in lang, with args replacing {names}. An unknown
// language, or a key missing there, falls back to English, then to the
// key itself, so the UI never loses a string.
func T(lang, key string, args ...any) string {
	mu.RLock()
	defer mu.RUnlock()
	msg, ok := catalogs[lang][key]
	if !ok {
		msg, ok = catalogs["en"][key]
		if !ok {
			return key
		}
	}
	for i := 0; i+1 < len(args); i += 2 {
		name, _ := args[i].(string)
		msg = strings.ReplaceAll(msg, "{"+name+"}", stringify(args[i+1]))
	}
	return msg
}

func stringify(v any) string {
	switch s := v.(type) {
	case string:
		return s
	default:
		return strings.TrimSpace(yamlScalar(v))
	}
}

func yamlScalar(v any) string {
	b, _ := yaml.Marshal(v)
	return string(b)
}
