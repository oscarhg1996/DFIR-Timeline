package server

import (
	"embed"
	"log"
	"net/http"
)

// Embed only explicitly approved frontend assets.
//
//go:embed web/index.html web/style.css web/app.js web/incidents.js web/storage.js web/timeline.js web/quick-input.html web/quick-input.js web/icon.png web/hunts.js web/hunt-intelligence.js web/hunt-intelligence-editor.js web/hunt-workflow.js web/hunt-quick-input.html
var webAssets embed.FS

// registerWebRoutes registers the public application
// shell and its static frontend resources.
func registerWebRoutes(mux *http.ServeMux) {
	mux.HandleFunc(
		"GET /hunt-quick-input",
		embeddedAssetHandler("web/hunt-quick-input.html", "text/html; charset=utf-8"),
	)
	mux.HandleFunc(
		"GET /assets/hunt-workflow.js",
		embeddedAssetHandler(
			"web/hunt-workflow.js",
			"text/javascript; charset=utf-8",
		),
	)
	mux.HandleFunc(
		"GET /assets/hunt-intelligence-editor.js",
		embeddedAssetHandler(
			"web/hunt-intelligence-editor.js",
			"text/javascript; charset=utf-8",
		),
	)
	mux.HandleFunc(
		"GET /assets/hunt-intelligence.js",
		embeddedAssetHandler(
			"web/hunt-intelligence.js",
			"text/javascript; charset=utf-8",
		),
	)
	mux.HandleFunc(
		"GET /assets/hunts.js",
		embeddedAssetHandler(
			"web/hunts.js",
			"text/javascript; charset=utf-8",
		),
	)
	mux.HandleFunc(
		"GET /assets/icon.png",
		embeddedAssetHandler("web/icon.png", "image/png"),
	)

	mux.HandleFunc(
		"GET /favicon.ico",
		embeddedAssetHandler("web/icon.png", "image/png"),
	)
	mux.HandleFunc(
		"GET /quick-input",
		embeddedAssetHandler(
			"web/quick-input.html",
			"text/html; charset=utf-8",
		),
	)

	mux.HandleFunc(
		"GET /assets/quick-input.js",
		embeddedAssetHandler(
			"web/quick-input.js",
			"text/javascript; charset=utf-8",
		),
	)
	mux.HandleFunc(
		"GET /assets/timeline.js",
		embeddedAssetHandler(
			"web/timeline.js",
			"text/javascript; charset=utf-8",
		),
	)
	mux.HandleFunc(
		"GET /{$}",
		embeddedAssetHandler(
			"web/index.html",
			"text/html; charset=utf-8",
		),
	)

	mux.HandleFunc(
		"GET /assets/style.css",
		embeddedAssetHandler(
			"web/style.css",
			"text/css; charset=utf-8",
		),
	)

	mux.HandleFunc(
		"GET /assets/app.js",
		embeddedAssetHandler(
			"web/app.js",
			"text/javascript; charset=utf-8",
		),
	)

	mux.HandleFunc(
		"GET /assets/incidents.js",
		embeddedAssetHandler(
			"web/incidents.js",
			"text/javascript; charset=utf-8",
		),
	)
	mux.HandleFunc(
		"GET /assets/storage.js",
		embeddedAssetHandler(
			"web/storage.js",
			"text/javascript; charset=utf-8",
		),
	)
}

// embeddedAssetHandler serves a fixed embedded resource.
// Request paths are never used to construct file paths.
func embeddedAssetHandler(
	path string,
	contentType string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		content, err := webAssets.ReadFile(path)
		if err != nil {
			log.Print("embedded asset read failed")

			http.Error(
				w,
				"Internal Server Error",
				http.StatusInternalServerError,
			)
			return
		}

		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(http.StatusOK)

		if _, err := w.Write(content); err != nil {
			log.Print("embedded asset response write failed")
		}
	}
}
