package gorilla

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/wasilak/go-hello-world/web/common"
)

func initGeneralMetrics() {
	// Register Go runtime metrics only if not already registered
	goCollector := collectors.NewGoCollector()
	processCollector := collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})

	// Use shared utility to prevent duplicate registration
	common.RegisterCollectorIfNotRegistered(goCollector)
	common.RegisterCollectorIfNotRegistered(processCollector)
}

// routeTemplate resolves the gorilla route template of a request.
func routeTemplate(r *http.Request) string {
	if route := mux.CurrentRoute(r); route != nil {
		tmpl, _ := route.GetPathTemplate()
		return tmpl
	}
	return ""
}

func init() {
	initGeneralMetrics()
}
