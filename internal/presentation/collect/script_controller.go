package collect

import (
	_ "embed"
	"net/http"
)

//go:embed script.js
var trackerScript []byte

func RegisterScript(mux *http.ServeMux) {
	mux.HandleFunc("GET /script.js", serveScript)
}

func serveScript(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	writer.Header().Set("Cache-Control", "public, max-age=3600")
	writer.Write(trackerScript)
}
