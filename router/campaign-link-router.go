package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

// SetCampaignLinkRouter serves the promotion links' short form, /c/<slug>, a
// redirect to the link's landing page with its utm tags (model.CampaignLink).
// corecode-infra's Caddyfile sends /c/* here through its catch-all.
func SetCampaignLinkRouter(router *gin.Engine) {
	router.GET("/c/:slug", middleware.RouteTag("web"), middleware.GlobalAPIRateLimit(), controller.RedirectCampaignLink)
}
