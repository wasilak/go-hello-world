package gorilla

import (
	"net/http"

	"github.com/gorilla/mux"
)

// routeTemplate resolves the gorilla route template of a request.
func routeTemplate(r *http.Request) string {
	if route := mux.CurrentRoute(r); route != nil {
		tmpl, _ := route.GetPathTemplate()
		return tmpl
	}
	return ""
}
