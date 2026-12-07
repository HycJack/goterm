package theme

import "embed"

// themes are the builtin theme files, taken at init.
//
//go:embed themes/*.yaml
var themes embed.FS

func init() {
	entries, err := themes.ReadDir("themes")
	if err != nil {
		return
	}
	for _, e := range entries {
		data, err := themes.ReadFile("themes/" + e.Name())
		if err != nil {
			continue
		}
		if t, err := Parse(data); err == nil {
			Register(t)
		}
	}
}
