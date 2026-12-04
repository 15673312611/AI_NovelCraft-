//go:build !embedded_admin_frontend

package webui

import "github.com/gin-gonic/gin"

// Mount is a no-op for source-tree development and tests that do not stage the
// built admin frontend. Release builds use the embedded_admin_frontend tag.
func Mount(_ *gin.Engine) {}
