package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

func registerStaticApps(r *gin.Engine, storefrontDist, adminDist string) {
	if adminDist != "" && dirExists(adminDist) {
		r.Static("/admin/assets", filepath.Join(adminDist, "assets"))
		staticFile(r, "/admin/brand-mark.svg", filepath.Join(adminDist, "brand-mark.svg"))
		r.GET("/admin", serveIndex(adminDist))
		r.GET("/admin/*path", serveIndex(adminDist))
	}

	if storefrontDist != "" && dirExists(storefrontDist) {
		r.Static("/assets", filepath.Join(storefrontDist, "assets"))
		for _, name := range []string{"brand-mark.svg", "og-card.svg", "product-placeholder.svg"} {
			staticFile(r, "/"+name, filepath.Join(storefrontDist, name))
		}
		r.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				c.JSON(http.StatusNotFound, gin.H{"code": "not_found", "message": "route not found"})
				return
			}
			c.File(filepath.Join(storefrontDist, "index.html"))
		})
	}
}

func serveIndex(dist string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.File(filepath.Join(dist, "index.html"))
	}
}

func staticFile(r *gin.Engine, route, path string) {
	if _, err := os.Stat(path); err == nil {
		r.StaticFile(route, path)
	}
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
