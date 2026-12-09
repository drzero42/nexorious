package epicgamesstore

import (
	"crypto/sha256"
	"slices"
	"strings"
)

// legendary's config directory holds its sign-in (user.json) and its
// per-game metadata cache (metadata/<app>.json), and files it rebuilds or
// refetches on every run. Only the first two are kept between operations, and
// apart: the sign-in is a secret, the cache is public catalog data and, on a
// large library, tens of megabytes (#1722). Every other file (assets.json,
// entitlements.json, aliases.json, ...) is dropped: legendary refetches or
// rebuilds it, and assets.json and entitlements.json list what the account
// owns, which is not catalog data.

// metadataPrefix is the cache files' directory in a snapshot path.
const metadataPrefix = metadataDir + "/"

// SplitSnapshot splits legendary's files (relative path → content, as
// CaptureSnapshot returns them) into the sign-in (user.json) and the metadata
// cache, keyed by file name within metadata/. Every other file is dropped.
// legacy reports whether files held anything besides user.json: a sign-in
// stored before #1722 holds the whole snapshot. A metadata path that is not a
// plain file name is dropped.
func SplitSnapshot(files map[string]string) (signIn, cache map[string]string, legacy bool) {
	signIn = map[string]string{}
	cache = map[string]string{}
	for path, content := range files {
		if path == userJSONFile {
			signIn[path] = content
			continue
		}
		legacy = true
		if name, ok := strings.CutPrefix(path, metadataPrefix); ok && validCacheName(name) {
			cache[name] = content
		}
	}
	return signIn, cache, legacy
}

// validCacheName reports whether name can be a metadata cache file: a plain
// file name, so restoring it writes inside metadata/.
func validCacheName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

// MetadataCache is a user's stored legendary metadata cache, and where a sync
// sends the changes to it.
type MetadataCache struct {
	// Files is the stored cache: file name within metadata/ → content.
	Files map[string]string
	// Save stores the files a run added, rewrote or removed. It is called
	// after each capture that has changes, unless placeholders could not be
	// removed. Nil stores nothing.
	Save func(CacheChanges) error
}

// CacheChanges is how a capture's metadata cache differs from the one the
// sync last restored or saved.
type CacheChanges struct {
	Written map[string]string // added or rewritten: file name → content
	Removed []string          // file names, sorted
}

// Empty reports whether nothing changed.
func (c CacheChanges) Empty() bool { return len(c.Written) == 0 && len(c.Removed) == 0 }

// cacheHashes maps each cache file to its content's hash, so a sync can tell
// what a capture changed without holding a second copy of the cache.
type cacheHashes map[string][sha256.Size]byte

func hashCache(files map[string]string) cacheHashes {
	h := make(cacheHashes, len(files))
	for name, content := range files {
		h[name] = sha256.Sum256([]byte(content))
	}
	return h
}

// diff returns how captured differs from the cache h was taken of.
func (h cacheHashes) diff(captured map[string]string) CacheChanges {
	var ch CacheChanges
	for name, content := range captured {
		if old, ok := h[name]; ok && old == sha256.Sum256([]byte(content)) {
			continue
		}
		if ch.Written == nil {
			ch.Written = map[string]string{}
		}
		ch.Written[name] = content
	}
	for name := range h {
		if _, ok := captured[name]; !ok {
			ch.Removed = append(ch.Removed, name)
		}
	}
	slices.Sort(ch.Removed)
	return ch
}

// sessionFiles joins a sign-in and a metadata cache into the files a session
// restores.
func sessionFiles(signIn, cache map[string]string) map[string]string {
	files := make(map[string]string, len(signIn)+len(cache))
	for path, content := range signIn {
		files[path] = content
	}
	for name, content := range cache {
		if validCacheName(name) {
			files[metadataPrefix+name] = content
		}
	}
	return files
}
