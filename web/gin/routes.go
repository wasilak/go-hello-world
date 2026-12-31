package gin

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/wasilak/go-hello-world/web/common"
)

func (s *Server) mainRoute(c *gin.Context) {
	ctx := c.Request.Context()
	response := s.SetMainResponse(ctx, c.Request)

	// Gin automatically handles JSON marshaling errors internally
	c.JSON(http.StatusOK, response)
}

func (s *Server) healthRoute(c *gin.Context) {
	// Gin automatically handles JSON marshaling errors internally
	c.JSON(http.StatusOK, common.HealthResponse{Status: "ok"})
}

func (s *Server) loggerRoute(c *gin.Context) {
	if status := s.AdminStatus(c.GetHeader("Authorization")); status != 0 {
		c.JSON(status, common.ErrorResponse{Error: http.StatusText(status)})
		return
	}
	ctx := c.Request.Context()
	levelParam := c.Query("level")
	response := s.SetLogLevelResponse(ctx, levelParam)

	// Gin automatically handles JSON marshaling errors internally
	c.JSON(http.StatusOK, response)
}

func (s *Server) switchRoute(c *gin.Context) {
	if status := s.AdminStatus(c.GetHeader("Authorization")); status != 0 {
		c.JSON(status, common.ErrorResponse{Error: http.StatusText(status)})
		return
	}
	ctx := c.Request.Context()
	nameParam := c.Query("name")
	response, err := s.SetFrameworkResponse(ctx, nameParam)
	if err != nil {
		c.JSON(http.StatusBadRequest, common.UnknownFrameworkResponse())
		return
	}

	// Gin automatically handles JSON marshaling errors internally
	c.JSON(http.StatusOK, response)
}
