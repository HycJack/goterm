package i18nkit

import (
	"testing"
)

func TestCatalogs(t *testing.T) {
	langs := Languages()
	if len(langs) < 2 {
		t.Fatalf("want en and zh, got %v", langs)
	}
	if T("zh", "new-tab") != "新建标签" {
		t.Errorf("zh new-tab: %q", T("zh", "new-tab"))
	}
	if T("en", "new-tab") != "New Tab" {
		t.Errorf("en new-tab: %q", T("en", "new-tab"))
	}
}

func TestInterpolate(t *testing.T) {
	got := T("zh", "chat-empty", "name", "Claude")
	if got != "与 Claude 开始对话。" {
		t.Errorf("interpolation: %q", got)
	}
}

func TestFallbacks(t *testing.T) {
	if got := T("fr", "new-tab"); got != "New Tab" {
		t.Errorf("unknown language should fall back to en: %q", got)
	}
	if got := T("en", "no-such-key"); got != "no-such-key" {
		t.Errorf("missing key should return the key: %q", got)
	}
}
