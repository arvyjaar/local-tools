package app

import "testing"

func TestCleanPrefix(t *testing.T) {
	for raw, want := range map[string]string{
		"":         "",
		"/":        "",
		"a":        "a/",
		"/a//b/":   "a/b/",
		"a b/c.d/": "a b/c.d/",
	} {
		if got, err := CleanPrefix(raw); err != nil || got != want {
			t.Errorf("CleanPrefix(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}

	for _, raw := range []string{"..", "a/../b", "./a"} {
		if _, err := CleanPrefix(raw); err == nil {
			t.Errorf("CleanPrefix(%q) should fail", raw)
		}
	}
}

func TestParentPrefix(t *testing.T) {
	for key, want := range map[string]string{
		"a.txt":   "",
		"a/":      "",
		"a/b/":    "a/",
		"a/b.txt": "a/",
	} {
		if got := ParentPrefix(key); got != want {
			t.Errorf("ParentPrefix(%q) = %q, want %q", key, got, want)
		}
	}
}
