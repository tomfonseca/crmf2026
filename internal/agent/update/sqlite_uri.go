package update

import (
	"net/url"
	"path/filepath"
)

func sqliteExistingURI(path string) string {
	p := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p, RawQuery: "mode=rw"}).String()
}
