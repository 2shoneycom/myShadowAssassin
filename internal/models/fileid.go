package models

import (
	"hash/fnv"
	"path/filepath"
)

// pathID is a stand-in identity for a file whose real one is unknown: unique
// per path, in a dev range real filesystems never use.
func pathID(p string) inode {
	h := fnv.New64a()
	h.Write([]byte(filepath.Clean(p)))
	return inode{dev: ^uint64(0), ino: h.Sum64()}
}
