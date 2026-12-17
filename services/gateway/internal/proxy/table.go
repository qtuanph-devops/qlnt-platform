// Package proxy resolves public paths to downstream services and forwards
// requests without interpreting their bodies.
package proxy

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Service identifies a downstream Go service.
type Service string

const (
	Identity     Service = "identity"
	Property     Service = "property"
	Billing      Service = "billing"
	Notification Service = "notification"
	BFF          Service = "bff"
	Reporting    Service = "reporting"
)

// Upstreams maps every routable service to its base URL.
type Upstreams map[Service]*url.URL

// MatchType controls how a route path is compared with the request path.
type MatchType uint8

const (
	// MatchPrefix matches the base path itself and every descendant path.
	MatchPrefix MatchType = iota
	// MatchExact matches only the base path.
	MatchExact
)

// Route is one method-sensitive path rule. An empty Method matches any method.
type Route struct {
	Method  string
	Path    string
	Match   MatchType
	Service Service
}

// Destination is the resolved upstream for a request.
type Destination struct {
	Service Service
	BaseURL *url.URL
}

// Table selects an upstream for an inbound method and path.
type Table struct {
	routes  []Route
	targets Upstreams
}

// NewTable validates and copies the upstream map and route list.
func NewTable(upstreams Upstreams, routes []Route) (*Table, error) {
	if len(upstreams) == 0 {
		return nil, fmt.Errorf("at least one upstream is required")
	}
	if len(routes) == 0 {
		return nil, fmt.Errorf("at least one route is required")
	}

	targets := make(Upstreams, len(upstreams))
	for service, base := range upstreams {
		if service == "" {
			return nil, fmt.Errorf("upstream service name must not be empty")
		}
		if base == nil {
			return nil, fmt.Errorf("upstream %q has a nil base URL", service)
		}
		if base.Scheme == "" || base.Host == "" {
			return nil, fmt.Errorf("upstream %q must have a scheme and host", service)
		}
		cloned := *base
		targets[service] = &cloned
	}

	copiedRoutes := make([]Route, len(routes))
	for i, route := range routes {
		if route.Path == "" || !strings.HasPrefix(route.Path, "/") {
			return nil, fmt.Errorf("route %d path must start with /, got %q", i, route.Path)
		}
		if route.Path != "/" && strings.HasSuffix(route.Path, "/") {
			return nil, fmt.Errorf("route %d path must not end with /, got %q", i, route.Path)
		}
		if route.Match != MatchPrefix && route.Match != MatchExact {
			return nil, fmt.Errorf("route %d has invalid match type %d", i, route.Match)
		}
		if _, ok := targets[route.Service]; !ok {
			return nil, fmt.Errorf("route %d references unknown upstream %q", i, route.Service)
		}
		copiedRoutes[i] = route
	}
	if err := validateRouteOrder(copiedRoutes); err != nil {
		return nil, err
	}

	return &Table{routes: copiedRoutes, targets: targets}, nil
}

func validateRouteOrder(routes []Route) error {
	for laterIndex := range routes {
		for earlierIndex := 0; earlierIndex < laterIndex; earlierIndex++ {
			earlier := routes[earlierIndex]
			later := routes[laterIndex]
			if sameRoute(earlier, later) {
				return fmt.Errorf("route %d duplicates route %d (%s %s)", laterIndex, earlierIndex, later.Method, later.Path)
			}
			if routeShadows(earlier, later) {
				return fmt.Errorf("route %d (%s %s) is shadowed by earlier route %d (%s %s)",
					laterIndex, later.Method, later.Path, earlierIndex, earlier.Method, earlier.Path)
			}
		}
	}
	return nil
}

func sameRoute(a, b Route) bool {
	return a.Method == b.Method && a.Path == b.Path && a.Match == b.Match && a.Service == b.Service
}

// routeShadows reports whether every request matched by later is already
// matched by earlier because earlier appears first in the table.
func routeShadows(earlier, later Route) bool {
	if earlier.Method != "" && earlier.Method != later.Method {
		return false
	}
	if earlier.Match == MatchExact {
		return later.Match == MatchExact && later.Path == earlier.Path
	}
	return later.Path == earlier.Path || strings.HasPrefix(later.Path, earlier.Path+"/")
}

// Resolve returns the first route matching the method and path.
func (t *Table) Resolve(method, path string) (Destination, bool) {
	for _, route := range t.routes {
		if route.Method != "" && route.Method != method {
			continue
		}
		if route.matches(path) {
			return Destination{Service: route.Service, BaseURL: t.targets[route.Service]}, true
		}
	}
	return Destination{}, false
}

func (r Route) matches(path string) bool {
	if r.Match == MatchExact {
		return path == r.Path
	}
	return path == r.Path || strings.HasPrefix(path, r.Path+"/")
}

// StandardRoutes is the public route table from docs/microservices-contract.md.
func StandardRoutes() []Route {
	return []Route{
		anyPrefix("/api/auth", Identity),
		anyExact("/api/user/home", Identity),
		anyExact("/api/user/change-password", Identity),
		anyPrefix("/admin", Identity),

		getExact("/api/admin/users", Identity),
		getPrefix("/api/admin/users/edit", Identity),
		getPrefix("/api/admin/users/resident-info", Identity),
		postExact("/api/admin/users/batch/notify", Notification),
		postPrefix("/api/admin/users", BFF),

		anyPrefix("/api/apartments", Property),
		anyPrefix("/api/admin/apartment-list", Property),

		anyPrefix("/api/bills", Billing),
		anyPrefix("/api/admin/bills", Billing),
		anyPrefix("/api/fee-units", Billing),
		anyPrefix("/api/utility-bills", Billing),
		anyPrefix("/api/payments", Billing),

		anyExact("/api/admin/send-noti", Notification),
		anyPrefix("/api/admin/notifications", Notification),
		anyPrefix("/api/notifications", Notification),

		anyExact("/api/user/apartment-detail", BFF),
		anyPrefix("/api/residents", BFF),

		anyPrefix("/api/reports", Reporting),
		anyExact("/api/admin/export/bills", Reporting),
		anyExact("/api/export/apartments", Reporting),
		anyExact("/api/export/users", Reporting),
	}
}

func anyPrefix(path string, service Service) Route {
	return Route{Path: path, Match: MatchPrefix, Service: service}
}

func anyExact(path string, service Service) Route {
	return Route{Path: path, Match: MatchExact, Service: service}
}

func getPrefix(path string, service Service) Route {
	return Route{Method: http.MethodGet, Path: path, Match: MatchPrefix, Service: service}
}

func getExact(path string, service Service) Route {
	return Route{Method: http.MethodGet, Path: path, Match: MatchExact, Service: service}
}

func postPrefix(path string, service Service) Route {
	return Route{Method: http.MethodPost, Path: path, Match: MatchPrefix, Service: service}
}

func postExact(path string, service Service) Route {
	return Route{Method: http.MethodPost, Path: path, Match: MatchExact, Service: service}
}
