package app

import "testing"

func TestProtectionCovering(t *testing.T) {
	p, err := parseProtection(" archive/ , backups")
	if err != nil {
		t.Fatal(err)
	}

	for key, want := range map[string]bool{
		"archive/":           true,  // the protected folder
		"archive/a/":         true,  // a subfolder inside it
		"archive/a/file.xls": true,  // a file inside it
		"backups/":           true,  // listed without a trailing slash
		"other/":             false, // unrelated folder
		"archive-old/":       false, // shares a name prefix, not the folder
		"archive.txt":        false, // file next to it
		"x/":                 false,
		"other/archive/":     false, // same name elsewhere
	} {
		if got := p.covering(key) != ""; got != want {
			t.Errorf("covering(%q) = %v, want %v", key, got, want)
		}
	}

	nested, _ := parseProtection("a/b/")
	if nested.covering("a/") != "a/b/" {
		t.Error("deleting a parent folder must be covered: it would delete a/b/")
	}
}

func TestParseProtectionRejectsBadInput(t *testing.T) {
	for _, raw := range []string{"/", "a/../b"} {
		if _, err := parseProtection(raw); err == nil {
			t.Errorf("parseProtection(%q) should fail", raw)
		}
	}
}
