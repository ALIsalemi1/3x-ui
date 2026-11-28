package sub

import (
	"io/fs"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

var hashedSubscriptionAsset = regexp.MustCompile(`-[A-Za-z0-9_-]{8,}\.[A-Za-z0-9]+$`)

func subscriptionAssetPath(requestPath, linksPath string) (string, bool) {
	if strings.HasPrefix(requestPath, "/assets/") {
		return strings.TrimPrefix(requestPath, "/assets/"), true
	}
	if linksPath != "/" && strings.HasPrefix(requestPath, strings.TrimRight(linksPath, "/")+"/") {
		_, name, ok := strings.Cut(requestPath, "/assets/")
		return name, ok
	}
	return "", false
}

func mountSubscriptionAssets(engine *gin.Engine, linksPath string, assets http.FileSystem) {
	compress := gzip.Gzip(gzip.DefaultCompression)
	engine.Use(func(c *gin.Context) {
		if _, ok := subscriptionAssetPath(c.Request.URL.Path, linksPath); ok {
			compress(c)
			return
		}
		c.Next()
	})
	serve := func(c *gin.Context, name string) {
		name = strings.TrimPrefix(name, "/")
		if !fs.ValidPath(name) {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		file, err := assets.Open(name)
		if err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		info, err := file.Stat()
		_ = file.Close()
		if err != nil || info.IsDir() {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Header("Vary", "Accept-Encoding")
		if hashedSubscriptionAsset.MatchString(name) {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			c.Header("Cache-Control", "public, max-age=3600")
		}
		c.FileFromFS(name, assets)
	}
	register := func(prefix string) {
		handler := func(c *gin.Context) { serve(c, c.Param("filepath")) }
		engine.GET(prefix+"/*filepath", handler)
		engine.HEAD(prefix+"/*filepath", handler)
	}
	register("/assets")
	if linksPath != "/" {
		register(strings.TrimRight(linksPath, "/") + "/assets")
		engine.Use(func(c *gin.Context) {
			if name, ok := subscriptionAssetPath(c.Request.URL.Path, linksPath); ok && name != "" {
				serve(c, name)
				c.Abort()
				return
			}
			c.Next()
		})
	}
}
