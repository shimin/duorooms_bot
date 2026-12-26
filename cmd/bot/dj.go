package main

import (
	"archive/zip"
	"bytes"
	"net/http"
)

// Build directly from embedded sources to keep the public download in sync
// with the version of the console in this release.
func djExtension(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"manifest.json", "mixer.js"} {
		data, err := files.ReadFile("dj/" + name)
		if err != nil {
			http.Error(w, "extension", 500)
			return
		}
		f, err := z.Create(name)
		if err != nil {
			http.Error(w, "zip", 500)
			return
		}
		if _, err = f.Write(data); err != nil {
			http.Error(w, "zip", 500)
			return
		}
	}
	if z.Close() != nil {
		http.Error(w, "zip", 500)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="2k-dj.zip"`)
	w.Write(buf.Bytes())
}
