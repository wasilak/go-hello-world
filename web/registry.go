package web

import (
	"github.com/wasilak/go-hello-world/web/chi"
	"github.com/wasilak/go-hello-world/web/common"
	"github.com/wasilak/go-hello-world/web/echo"
	"github.com/wasilak/go-hello-world/web/fiber"
	"github.com/wasilak/go-hello-world/web/gin"
	"github.com/wasilak/go-hello-world/web/gorilla"
)

// ServerFactory builds a web server for one framework.
type ServerFactory func(*common.WebServer) common.WebServerInterface

type registration struct {
	name    string
	factory ServerFactory
}

// registry is ordered: the order is the one shown in the flag help and in error messages.
var registry = []registration{
	{"gorilla", func(ws *common.WebServer) common.WebServerInterface { return &gorilla.Server{WebServer: ws} }},
	{"echo", func(ws *common.WebServer) common.WebServerInterface { return &echo.Server{WebServer: ws} }},
	{"gin", func(ws *common.WebServer) common.WebServerInterface { return &gin.Server{WebServer: ws} }},
	{"chi", func(ws *common.WebServer) common.WebServerInterface { return &chi.Server{WebServer: ws} }},
	{"fiber", func(ws *common.WebServer) common.WebServerInterface { return &fiber.Server{WebServer: ws} }},
}

func init() {
	// common cannot import this package, so it validates names against this list.
	for _, r := range registry {
		common.ValidFrameworks = append(common.ValidFrameworks, r.name)
	}
}

// NewServer builds the server for a framework name, or returns false for an unknown name.
func NewServer(name string, ws *common.WebServer) (common.WebServerInterface, bool) {
	for _, r := range registry {
		if r.name == name {
			return r.factory(ws), true
		}
	}
	return nil, false
}
