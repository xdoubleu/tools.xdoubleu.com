package spa

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
)

const (
	// artworkFile maps each app id with home-screen artwork to its name. It is
	// web/lib/app-artwork.json, copied into the build by scripts/generate-icons.mjs.
	artworkFile    = "icons/artwork.json"
	manifestPrefix = "/manifest/"
)

// Tags of the suite-wide shell that an app's variant replaces.
var (
	manifestTag = regexp.MustCompile(`<link[^>]*rel="manifest"[^>]*>`)
	iconTag     = regexp.MustCompile(`<link[^>]*rel="icon"[^>]*>`)
	appleTag    = regexp.MustCompile(`<link[^>]*rel="apple-touch-icon"[^>]*>`)
	appTitleTag = regexp.MustCompile(`<meta[^>]*name="apple-mobile-web-app-title"[^>]*>`)
)

// loadArtwork reads the artwork list; without one no app gets its own icons.
func loadArtwork(root *os.Root) map[string]string {
	apps := map[string]string{}
	raw, err := root.ReadFile(artworkFile)
	if err != nil {
		return apps
	}
	if json.Unmarshal(raw, &apps) != nil {
		return map[string]string{}
	}
	return apps
}

// artworkApp is the app with artwork owning urlPath, or "".
func (h *Handler) artworkApp(urlPath string) string {
	first, _, _ := strings.Cut(strings.TrimPrefix(urlPath, "/"), "/")
	if _, ok := h.artwork[first]; ok {
		return first
	}
	return ""
}

// appIndex is the shell with the app's manifest, icons and home-screen title,
// so Add to Home Screen sees them before any JS runs.
func (h *Handler) appIndex(app string) []byte {
	h.variantsMu.Lock()
	defer h.variantsMu.Unlock()
	key := "app:" + app
	if body, ok := h.variants[key]; ok {
		return body
	}
	body := h.index
	for tag, repl := range map[*regexp.Regexp]string{
		manifestTag: `<link rel="manifest" href="/manifest/` + app + `.webmanifest" />`,
		iconTag: `<link rel="icon" id="app-icon" href="/icons/` + app +
			`.svg" type="image/svg+xml" />`,
		appleTag: `<link rel="apple-touch-icon" id="app-apple-icon" href="/icons/` +
			app + `-apple.png" />`,
		appTitleTag: `<meta name="apple-mobile-web-app-title" content="` +
			htmlEscape(h.artwork[app]) + `" />`,
	} {
		body = tag.ReplaceAllLiteral(body, []byte(repl))
	}
	h.variants[key] = bytes.Clone(body)
	return h.variants[key]
}

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

type appManifest struct {
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	BackgroundColor string         `json:"background_color"`
	ThemeColor      string         `json:"theme_color"`
	Icons           []manifestIcon `json:"icons"`
}

// serveAppManifest serves /manifest/<app>.webmanifest, which installs the app
// with its own name and icon, opening at its own route.
func (h *Handler) serveAppManifest(w http.ResponseWriter, r *http.Request) {
	app := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, manifestPrefix), extManifest)
	name, ok := h.artwork[app]
	if !ok || strings.Contains(app, "/") {
		http.NotFound(w, r)
		return
	}
	const png = "image/png"
	base := "/icons/" + app
	body, _ := json.Marshal(appManifest{
		Name:            name,
		ShortName:       name,
		StartURL:        "/" + app,
		Scope:           "/" + app,
		Display:         "standalone",
		BackgroundColor: "#ffffff",
		ThemeColor:      "#7c3aed",
		Icons: []manifestIcon{
			{Src: base + ".svg", Sizes: "any", Type: "image/svg+xml", Purpose: ""},
			{Src: base + "-192.png", Sizes: "192x192", Type: png, Purpose: ""},
			{Src: base + "-512.png", Sizes: "512x512", Type: png, Purpose: ""},
			{Src: base + "-512.png", Sizes: "512x512", Type: png, Purpose: "maskable"},
		},
	})
	h.serveBytes(w, r, body, "application/manifest+json", revalidateCache)
}
