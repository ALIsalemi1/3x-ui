package sub

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func TestSubscriptionAssetsCompressionAndCaching(t *testing.T) {
	payload := []byte(strings.Repeat("const subscription = 'test';\n", 6000))
	engine := gin.New()
	mountSubscriptionAssets(engine, "/subscription/", http.FS(fstest.MapFS{
		"subpage-abc12345.js": &fstest.MapFile{Data: payload},
		"plain.css": &fstest.MapFile{Data: []byte("body{}")},
	}))
	engine.GET("/subscription/client", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.String(http.StatusOK, "private subscription")
	})
	for _, path := range []string{"/assets/subpage-abc12345.js", "/subscription/assets/subpage-abc12345.js", "/subscription/client/assets/subpage-abc12345.js"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Accept-Encoding", "gzip")
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		if response.Code != http.StatusOK || response.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(response.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("asset not compressed/cached at %s: %d %v", path, response.Code, response.Header())
		}
		reader, err := gzip.NewReader(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil || !bytes.Equal(decoded, payload) {
			t.Fatalf("compressed asset changed: %v", err)
		}
	}
	for _, path := range []string{"/assets/missing-abc12345.js", "/assets/../secret", "/assets/"} {
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "" {
			t.Fatalf("invalid asset was served/cached: %s, %d, %v", path, response.Code, response.Header())
		}
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/subscription/client", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	engine.ServeHTTP(response, request)
	if response.Body.String() != "private subscription" || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Encoding") != "" {
		t.Fatal("private subscription responses must not get static-asset caching or compression")
	}
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/assets/subpage-abc12345.js", nil))
	if !bytes.Equal(response.Body.Bytes(), payload) || response.Header().Get("Content-Encoding") != "" {
		t.Fatal("clients without gzip support must receive the original asset")
	}
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodHead, "/assets/subpage-abc12345.js", nil))
	if response.Code != http.StatusOK || response.Body.Len() != 0 || !strings.Contains(response.Header().Get("Cache-Control"), "immutable") {
		t.Fatal("HEAD must retain asset headers without a body")
	}
}
