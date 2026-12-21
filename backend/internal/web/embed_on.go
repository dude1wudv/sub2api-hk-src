//go:build embed

package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	htmlpkg "html"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

const (
	// NonceHTMLPlaceholder is the placeholder for nonce in HTML script tags
	NonceHTMLPlaceholder = "__CSP_NONCE_VALUE__"
)

//go:embed all:dist
var frontendFS embed.FS

//go:embed all:image2-dist
var image2FS embed.FS

//go:embed all:charity-dist
var charityFS embed.FS

// PublicSettingsProvider is an interface to fetch public settings
type PublicSettingsProvider interface {
	GetPublicSettingsForInjection(ctx context.Context) (any, error)
}

// FrontendServer serves the embedded frontend with settings injection
type FrontendServer struct {
	distFS           fs.FS
	fileServer       http.Handler
	baseHTML         []byte
	cache            *HTMLCache
	settings         PublicSettingsProvider
	overrideDir      string // local file override directory
	image2DistFS     fs.FS
	image2FileServer http.Handler
}

// NewFrontendServer creates a new frontend server with settings injection
func NewFrontendServer(settingsProvider PublicSettingsProvider) (*FrontendServer, error) {
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		return nil, err
	}

	// Read base HTML once
	file, err := distFS.Open("index.html")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	baseHTML, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	image2DistFS, err := fs.Sub(image2FS, "image2-dist")
	if err != nil {
		return nil, err
	}
	image2Index, err := image2DistFS.Open("index.html")
	if err != nil {
		return nil, err
	}
	defer func() { _ = image2Index.Close() }()

	cache := NewHTMLCache()
	cache.SetBaseHTML(baseHTML)

	return &FrontendServer{
		distFS:           distFS,
		fileServer:       http.FileServer(http.FS(distFS)),
		baseHTML:         baseHTML,
		cache:            cache,
		settings:         settingsProvider,
		overrideDir:      filepath.Join("data", "public"),
		image2DistFS:     image2DistFS,
		image2FileServer: http.StripPrefix("/image2/", http.FileServer(http.FS(image2DistFS))),
	}, nil
}

// InvalidateCache invalidates the HTML cache (call when settings change)
func (s *FrontendServer) InvalidateCache() {
	if s != nil && s.cache != nil {
		s.cache.Invalidate()
	}
}

// Middleware returns the Gin middleware handler
func (s *FrontendServer) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		// Skip API routes
		if shouldBypassEmbeddedFrontend(path) {
			c.Next()
			return
		}

		if serveChatStatic(c, s.distFS) {
			return
		}

		if s.serveImage2(c) {
			return
		}

		if isDownstreamFrontendPath(path) {
			serveDownstreamHTML(c, s.baseHTML)
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		// For index.html, always serve with injected settings
		if cleanPath == "index.html" {
			s.serveIndexHTML(c)
			return
		}

		// Try local override first
		if s.tryServeOverride(c, cleanPath) {
			return
		}

		// Missing embedded files: return 404 + no-store for /assets/* so version
		// transitions never serve or cache index.html as a JS/CSS bundle.
		if !s.fileExists(cleanPath) {
			if isEmbeddedAssetPath(cleanPath) {
				serveMissingAsset(c)
				return
			}
			s.serveIndexHTML(c)
			return
		}

		// Serve static files normally (hashed assets get long-lived cache headers)
		applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
		s.fileServer.ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}

func (s *FrontendServer) serveImage2(c *gin.Context) bool {
	return serveImage2Static(c, s.image2DistFS, s.image2FileServer, filepath.Join(s.overrideDir, "image2"))
}

// serveChatStatic never falls back to either SPA for a missing chat resource.
// The fork is exclusively served from this build's embedded dist, not overrides.
func serveChatStatic(c *gin.Context, distFS fs.FS) bool {
	requestPath := c.Request.URL.Path
	if requestPath != "/chat-app" && !strings.HasPrefix(requestPath, "/chat-app/") {
		return false
	}
	if requestPath == "/chat-app" {
		c.Redirect(http.StatusPermanentRedirect, "/chat-app/")
		c.Abort()
		return true
	}
	name := strings.TrimPrefix(requestPath, "/")
	if name == "chat-app/" {
		name += "index.html"
	}
	info, err := fs.Stat(distFS, name)
	if !fs.ValidPath(name) || err != nil || info.IsDir() {
		c.String(http.StatusNotFound, "Chat resource not found")
		c.Abort()
		return true
	}
	if name == "chat-app/index.html" {
		content, readErr := fs.ReadFile(distFS, name)
		if readErr != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return true
		}
		// Keep CDN transformations out of this immutable, same-origin app shell.
		c.Header("Cache-Control", "no-cache, no-transform")
		c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	} else {
		applyStaticAssetCacheHeaders(c.Writer.Header(), name)
		http.FileServer(http.FS(distFS)).ServeHTTP(c.Writer, c.Request)
	}
	c.Abort()
	return true
}

func serveImage2Static(c *gin.Context, distFS fs.FS, fileServer http.Handler, overrideDir string) bool {
	path := strings.TrimPrefix(c.Request.URL.Path, "/")
	if path != "image2" && !strings.HasPrefix(path, "image2/") {
		return false
	}

	cleanPath := strings.TrimPrefix(strings.TrimPrefix(path, "image2"), "/")
	if cleanPath == "" {
		cleanPath = "index.html"
	}

	file, err := distFS.Open(cleanPath)
	if cleanPath == "index.html" || err != nil {
		if err == nil {
			_ = file.Close()
		}
		serveImage2IndexHTML(c, distFS)
		return true
	}
	_ = file.Close()

	if tryServeOverrideFile(c, overrideDir, cleanPath) {
		return true
	}

	applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
	originalPath := c.Request.URL.Path
	c.Request.URL.Path = "/image2/" + cleanPath
	defer func() { c.Request.URL.Path = originalPath }()
	fileServer.ServeHTTP(c.Writer, c.Request)
	c.Abort()
	return true
}

func serveImage2IndexHTML(c *gin.Context, distFS fs.FS) {
	file, err := distFS.Open("index.html")
	if err != nil {
		c.String(http.StatusNotFound, "Image playground not found")
		c.Abort()
		return
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to read image playground index.html")
		c.Abort()
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

func (s *FrontendServer) fileExists(path string) bool {
	file, err := s.distFS.Open(path)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

// tryServeOverride checks if a local override file exists and serves it.
// Files in overrideDir take precedence over embedded files.
func (s *FrontendServer) tryServeOverride(c *gin.Context, cleanPath string) bool {
	if s.overrideDir == "" {
		return false
	}
	filePath := filepath.Join(s.overrideDir, filepath.Clean("/"+cleanPath))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	c.File(filePath)
	c.Abort()
	return true
}

func (s *FrontendServer) serveIndexHTML(c *gin.Context) {
	// Get nonce from context (generated by SecurityHeaders middleware)
	nonce := middleware.GetNonceFromContext(c)

	// Check cache first
	cached := s.cache.Get()
	if cached != nil {
		// A matching ETag is only enough for 304 when the response has no
		// per-request nonce. Otherwise the browser would reuse HTML carrying a
		// stale nonce that no longer matches the CSP header of this request.
		if nonce == "" {
			if match := c.GetHeader("If-None-Match"); match == cached.ETag {
				applyHTMLNoCacheHeaders(c.Writer.Header())
				c.Status(http.StatusNotModified)
				c.Abort()
				return
			}
		}

		// Replace nonce placeholder with actual nonce before serving
		content := replaceNoncePlaceholder(cached.Content, nonce)

		c.Header("ETag", cached.ETag)
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", content)
		c.Abort()
		return
	}

	// Cache miss - fetch settings and render
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	settings, err := s.settings.GetPublicSettingsForInjection(ctx)
	if err != nil {
		// Fallback: serve without injection
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", s.baseHTML)
		c.Abort()
		return
	}

	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		// Fallback: serve without injection
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", s.baseHTML)
		c.Abort()
		return
	}

	rendered := s.injectSettings(settingsJSON)
	s.cache.Set(rendered, settingsJSON)

	// Replace nonce placeholder with actual nonce before serving
	content := replaceNoncePlaceholder(rendered, nonce)

	cached = s.cache.Get()
	if cached != nil {
		c.Header("ETag", cached.ETag)
	}
	applyHTMLNoCacheHeaders(c.Writer.Header())
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

func (s *FrontendServer) injectSettings(settingsJSON []byte) []byte {
	// Create the script tag to inject with nonce placeholder
	// The placeholder will be replaced with actual nonce at request time
	script := []byte(`<script nonce="` + NonceHTMLPlaceholder + `">window.__APP_CONFIG__=` + string(settingsJSON) + `;</script>`)

	// Inject before </head>
	headClose := []byte("</head>")
	result := bytes.Replace(s.baseHTML, headClose, append(script, headClose...), 1)

	// Apply custom branding before the browser paints the static defaults.
	result = injectSiteTitle(result, settingsJSON)
	result = injectSiteFavicon(result, settingsJSON)

	return result
}

// injectSiteFavicon replaces the static favicon with a configured, browser-safe image URL.
func injectSiteFavicon(html, settingsJSON []byte) []byte {
	var cfg struct {
		SiteLogo string `json:"site_logo"`
	}
	if err := json.Unmarshal(settingsJSON, &cfg); err != nil {
		return html
	}

	logoURL := safeImageURL(cfg.SiteLogo)
	if logoURL == "" {
		return html
	}

	linkStart := bytes.Index(html, []byte(`<link rel="icon"`))
	if linkStart == -1 {
		return html
	}
	linkEndOffset := bytes.IndexByte(html[linkStart:], '>')
	if linkEndOffset == -1 {
		return html
	}
	linkEnd := linkStart + linkEndOffset + 1
	replacement := []byte(`<link rel="icon" href="` + htmlpkg.EscapeString(logoURL) + `" />`)

	var buf bytes.Buffer
	buf.Write(html[:linkStart])
	buf.Write(replacement)
	buf.Write(html[linkEnd:])
	return buf.Bytes()
}

func safeImageURL(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return trimmed
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "data:image/png;") ||
		strings.HasPrefix(lower, "data:image/jpeg;") ||
		strings.HasPrefix(lower, "data:image/webp;") ||
		strings.HasPrefix(lower, "data:image/gif;") {
		return trimmed
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	return trimmed
}

// injectSiteTitle replaces the static <title> in HTML with the configured site name.
// This ensures the browser tab shows the correct title before JS executes.
func injectSiteTitle(html, settingsJSON []byte) []byte {
	var cfg struct {
		SiteName string `json:"site_name"`
	}
	if err := json.Unmarshal(settingsJSON, &cfg); err != nil || cfg.SiteName == "" {
		return html
	}
	return replaceHTMLTitle(html, cfg.SiteName+" - AI API Gateway")
}

func replaceHTMLTitle(html []byte, title string) []byte {
	// Find and replace the existing <title>...</title>
	titleStart := bytes.Index(html, []byte("<title>"))
	titleEnd := bytes.Index(html, []byte("</title>"))
	if titleStart == -1 || titleEnd == -1 || titleEnd <= titleStart {
		return html
	}

	newTitle := []byte("<title>" + htmlpkg.EscapeString(title) + "</title>")
	var buf bytes.Buffer
	buf.Write(html[:titleStart])
	buf.Write(newTitle)
	buf.Write(html[titleEnd+len("</title>"):])
	return buf.Bytes()
}

func isDownstreamFrontendPath(path string) bool {
	slug, ok := strings.CutPrefix(path, "/d/")
	slug = strings.TrimSuffix(slug, "/")
	return ok && slug != "" && !strings.Contains(slug, "/")
}

func serveDownstreamHTML(c *gin.Context, baseHTML []byte) {
	content := replaceHTMLTitle(baseHTML, "API Usage Console")
	content = bytes.Replace(content, []byte(`href="/logo.svg"`), []byte(`href="data:,"`), 1)
	applyHTMLNoCacheHeaders(c.Writer.Header())
	c.Header("Referrer-Policy", "no-referrer")
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

// replaceNoncePlaceholder replaces the nonce placeholder with actual nonce value
func replaceNoncePlaceholder(html []byte, nonce string) []byte {
	return bytes.ReplaceAll(html, []byte(NonceHTMLPlaceholder), []byte(nonce))
}

// ServeEmbeddedFrontend returns a middleware for serving embedded frontend
// This is the legacy function for backward compatibility when no settings provider is available
func ServeEmbeddedFrontend() gin.HandlerFunc {
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		panic("failed to get dist subdirectory: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(distFS))
	image2DistFS, err := fs.Sub(image2FS, "image2-dist")
	if err != nil {
		panic("failed to get image playground dist subdirectory: " + err.Error())
	}
	image2FileServer := http.StripPrefix("/image2/", http.FileServer(http.FS(image2DistFS)))
	overrideDir := filepath.Join("data", "public")

	return func(c *gin.Context) {
		path := c.Request.URL.Path

		if shouldBypassEmbeddedFrontend(path) {
			c.Next()
			return
		}

		if serveChatStatic(c, distFS) {
			return
		}

		if serveImage2Static(c, image2DistFS, image2FileServer, filepath.Join(overrideDir, "image2")) {
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		if cleanPath != "index.html" {
			if tryServeOverrideFile(c, overrideDir, cleanPath) {
				return
			}
		}

		if file, err := distFS.Open(cleanPath); err == nil {
			_ = file.Close()
			applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
			fileServer.ServeHTTP(c.Writer, c.Request)
			c.Abort()
			return
		}

		if cleanPath != "index.html" && isEmbeddedAssetPath(cleanPath) {
			serveMissingAsset(c)
			return
		}
		serveIndexHTML(c, distFS)
	}
}

func serveMissingAsset(c *gin.Context) {
	c.Header("Cache-Control", missingAssetCacheControl)
	c.String(http.StatusNotFound, "asset not found")
	c.Abort()
}

// tryServeOverrideFile is a standalone version of tryServeOverride for legacy usage.
func tryServeOverrideFile(c *gin.Context, overrideDir, cleanPath string) bool {
	if overrideDir == "" {
		return false
	}
	filePath := filepath.Join(overrideDir, filepath.Clean("/"+cleanPath))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	c.File(filePath)
	c.Abort()
	return true
}

func shouldBypassEmbeddedFrontend(path string) bool {
	trimmed := strings.TrimSpace(path)
	return strings.HasPrefix(trimmed, "/api/") ||
		trimmed == "/internal/chat/auxiliary" ||
		strings.HasPrefix(trimmed, "/internal/chat/auxiliary/") ||
		trimmed == "/.well-known/oauth-protected-resource" ||
		trimmed == "/.well-known/oauth-protected-resource/api/v1/mcp" ||
		trimmed == "/.well-known/oauth-authorization-server" ||
		strings.HasPrefix(trimmed, "/v1/") ||
		strings.HasPrefix(trimmed, "/anthropic/v1/") ||
		trimmed == "/files" ||
		strings.HasPrefix(trimmed, "/files/") ||
		strings.HasPrefix(trimmed, "/v1beta/") ||
		strings.HasPrefix(trimmed, "/backend-api/") ||
		strings.HasPrefix(trimmed, "/antigravity/") ||
		strings.HasPrefix(trimmed, "/setup/") ||
		trimmed == "/health" ||
		trimmed == "/models" ||
		strings.HasPrefix(trimmed, "/models/") ||
		trimmed == "/responses" ||
		strings.HasPrefix(trimmed, "/responses/") ||
		trimmed == "/chat/completions" ||
		trimmed == "/embeddings" ||
		trimmed == "/messages/count_tokens" ||
		trimmed == "/alpha/search" ||
		trimmed == "/web_search" ||
		trimmed == "/x_search" ||
		trimmed == "/tts" ||
		trimmed == "/stt" ||
		trimmed == "/realtime" ||
		trimmed == "/custom-voices" ||
		strings.HasPrefix(trimmed, "/custom-voices/") ||
		trimmed == "/contents/generations/tasks" ||
		strings.HasPrefix(trimmed, "/contents/generations/tasks/") ||
		trimmed == "/v3/contents/generations/tasks" ||
		strings.HasPrefix(trimmed, "/v3/contents/generations/tasks/") ||
		strings.HasPrefix(trimmed, "/images/") ||
		trimmed == "/videos" ||
		strings.HasPrefix(trimmed, "/videos/")
}

func serveIndexHTML(c *gin.Context, fsys fs.FS) {
	file, err := fsys.Open("index.html")
	if err != nil {
		c.String(http.StatusNotFound, "Frontend not found")
		c.Abort()
		return
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to read index.html")
		c.Abort()
		return
	}

	if isDownstreamFrontendPath(c.Request.URL.Path) {
		serveDownstreamHTML(c, content)
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

func HasEmbeddedFrontend() bool {
	_, err := frontendFS.ReadFile("dist/index.html")
	return err == nil
}

// ServeEmbeddedCharityFrontend 托管独立的 free.xjtu.shop 公益站静态 SPA（charity-dist）。
func ServeEmbeddedCharityFrontend() gin.HandlerFunc {
	distFS, err := fs.Sub(charityFS, "charity-dist")
	if err != nil {
		return func(c *gin.Context) {
			c.String(http.StatusNotFound, "Charity frontend not found")
			c.Abort()
		}
	}
	fileServer := http.FileServer(http.FS(distFS))

	serveCharityIndex := func(c *gin.Context) {
		file, openErr := distFS.Open("index.html")
		if openErr != nil {
			c.String(http.StatusNotFound, "Charity frontend not found")
			c.Abort()
			return
		}
		defer func() { _ = file.Close() }()

		content, readErr := io.ReadAll(file)
		if readErr != nil {
			c.String(http.StatusInternalServerError, "Failed to read charity index.html")
			c.Abort()
			return
		}
		if nonce := middleware.GetNonceFromContext(c); nonce != "" {
			content = bytes.ReplaceAll(content, []byte(NonceHTMLPlaceholder), []byte(nonce))
		}
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "text/html; charset=utf-8", content)
		c.Abort()
	}

	return func(c *gin.Context) {
		cleanPath := strings.TrimPrefix(path.Clean("/"+c.Request.URL.Path), "/")
		if cleanPath == "" || cleanPath == "." || cleanPath == "index.html" {
			serveCharityIndex(c)
			return
		}
		f, openErr := distFS.Open(cleanPath)
		if openErr != nil {
			// SPA fallback（静态资源路径缺失则返回 404，避免用 HTML 响应 .js/.css 请求）
			if strings.HasPrefix(cleanPath, "assets/") || strings.Contains(path.Base(cleanPath), ".") {
				c.Status(http.StatusNotFound)
				c.Abort()
				return
			}
			serveCharityIndex(c)
			return
		}
		info, statErr := f.Stat()
		_ = f.Close()
		if statErr != nil || info.IsDir() {
			serveCharityIndex(c)
			return
		}
		applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
		fileServer.ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}
