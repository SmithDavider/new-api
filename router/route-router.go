package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

func registerRouteRoutes(apiRouter *gin.RouterGroup) {
	routeRoute := apiRouter.Group("/route")
	routeRoute.Use(middleware.UserAuth(), middleware.DisableCache())
	{
		routeRoute.GET("/overview", controller.GetRouteOverview)
		routeRoute.GET("/events", controller.GetRouteEvents)
		routeRoute.POST("/bindings/:id/activate", controller.ActivateRouteBinding)
		routeRoute.PUT("/bindings/:id/failover", controller.UpdateRouteBindingFailover)
	}

	adminRoute := apiRouter.Group("/route/admin")
	adminRoute.Use(middleware.AdminAuth(), middleware.DisableCache())
	{
		adminRoute.GET("/settings", controller.GetRouteGlobalSetting)
		adminRoute.PUT("/settings", controller.UpdateRouteGlobalSetting)
		adminRoute.GET("/scope-options", controller.GetRouteScopeOptions)

		adminRoute.GET("/profiles", controller.GetRouteProfiles)
		adminRoute.POST("/profiles", controller.CreateRouteProfile)
		adminRoute.GET("/profiles/:id", controller.GetRouteProfile)
		adminRoute.PUT("/profiles/:id", controller.UpdateRouteProfile)
		adminRoute.DELETE("/profiles/:id", controller.DeleteRouteProfile)

		adminRoute.GET("/bindings", controller.GetRouteBindings)
		adminRoute.POST("/bindings", controller.CreateRouteBinding)
		adminRoute.PUT("/bindings/:id", controller.UpdateRouteBinding)
		adminRoute.DELETE("/bindings/:id", controller.DeleteRouteBinding)

		adminRoute.GET("/health", controller.GetRouteHealth)
		adminRoute.POST("/health/reset", controller.ResetRouteHealth)
	}
}
