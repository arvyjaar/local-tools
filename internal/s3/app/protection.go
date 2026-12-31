package app

import (
	"context"
	"fmt"
	"path"
	"strings"
)

type ProtectionService struct {
	store     Store
	protected protection
}

func NewProtectionService(store Store, protectedFolders string) (*ProtectionService, error) {
	protected, err := parseProtection(protectedFolders)
	if err != nil {
		return nil, err
	}
	return &ProtectionService{store: store, protected: protected}, nil
}

// A folder is protected when it is listed in PROTECTED_PREFIXES (protection, fixed at startup) or
// its marker carries the protected flag (toggled in the UI). Deleting anything that would remove
// data inside a protected folder needs the name of what is deleted typed: the protected folder,
// anything inside it, or a parent folder that contains it.

// protection holds the folders from PROTECTED_PREFIXES.
type protection []string // folder prefixes, each ending in "/"

func parseProtection(raw string) (protection, error) {
	var p protection

	for item := range strings.SplitSeq(raw, ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}

		prefix, err := CleanPrefix(strings.TrimSpace(item))
		if err != nil || prefix == "" {
			return nil, fmt.Errorf("invalid protected folder %q", item)
		}

		p = append(p, prefix)
	}

	return p, nil
}

// covering returns the protected folder that deleting key (a file, or a folder ending in "/")
// would delete or delete from, or "".
func (p protection) covering(key string) string {
	for _, prefix := range p {
		if strings.HasPrefix(key, prefix) { // the folder itself or something inside it
			return prefix
		}

		if strings.HasSuffix(key, "/") && strings.HasPrefix(prefix, key) { // a parent folder
			return prefix
		}
	}

	return ""
}

// isFolder reports whether key is itself one of the protected folders, to mark it in the UI.
func (p protection) isFolder(key string) bool {
	for _, prefix := range p {
		if key == prefix {
			return true
		}
	}

	return false
}

// ConfirmName is what the user must type to delete key: its last path segment.
func ConfirmName(key string) string {
	return path.Base(key) // path.Base drops a trailing "/"
}

// inside reports whether prefix is a protected folder or lies inside one.
func (p protection) inside(prefix string) bool {
	for _, protected := range p {
		if strings.HasPrefix(prefix, protected) {
			return true
		}
	}

	return false
}

// folderChain returns the folders containing key, outermost first, and key itself when it is a
// folder: "a/b/c.txt" gives a/, a/b/; "a/b/" gives a/, a/b/.
func folderChain(key string) []string {
	var chain []string

	for i, c := range key {
		if c == '/' {
			chain = append(chain, key[:i+1])
		}
	}

	return chain
}

// Locked reports whether folder e is itself protected, by its flag or by the configuration.
func (s *ProtectionService) Locked(e Entry) bool { return e.Protected || s.protected.isFolder(e.Key) }

// ConfigLocked reports whether folder key is protected by the configuration, so it cannot be unlocked.
func (s *ProtectionService) ConfigLocked(key string) bool { return s.protected.isFolder(key) }

// NameToType returns the name to type before deleting e, or "" when no protection is known from the
// listing. Protected folders deeper down are only found
// when deleting (see checkDelete).
func (s *ProtectionService) NameToType(e Entry, insideProtected bool) string {
	if insideProtected || e.Protected || s.protected.covering(e.Key) != "" {
		return ConfirmName(e.Key)
	}

	return ""
}

// protectedBy returns a protected folder that deleting key would delete or delete from, or "".
func (s *ProtectionService) protectedBy(ctx context.Context, key string) (string, error) {
	if folder := s.protected.covering(key); folder != "" {
		return folder, nil
	}

	chain := folderChain(key)

	flags, err := s.store.ProtectedFolders(ctx, chain)
	if err != nil {
		return "", err
	}

	for _, folder := range chain {
		if flags[folder] {
			return folder, nil
		}
	}

	if !strings.HasSuffix(key, "/") {
		return "", nil
	}

	return s.store.ProtectedBelow(ctx, key)
}

// insideProtected reports whether prefix is a protected folder or inside one.
func (s *ProtectionService) insideProtected(ctx context.Context, prefix string) (bool, error) {
	if prefix == "" {
		return false, nil
	}

	if s.protected.inside(prefix) {
		return true, nil
	}

	flags, err := s.store.ProtectedFolders(ctx, folderChain(prefix))
	if err != nil {
		return false, err
	}

	for _, protected := range flags {
		if protected {
			return true, nil
		}
	}

	return false, nil
}
