package tcpguard

import (
	"context"
	"testing"
)

func TestHandleValidation(t *testing.T) {
	handler := func(context.Context, Request) (any, error) { return nil, nil }
	invalid := func(Handler) Handler { return nil }

	for _, tc := range []struct {
		name       string
		handler    Handler
		middleware []Middleware
		want       string
	}{
		{"", handler, nil, "tcpguard: empty method name"},
		{"auth.login", handler, nil, "tcpguard: reserved method: auth.login"},
		{"auth.logout", handler, nil, "tcpguard: reserved method: auth.logout"},
		{"ping", nil, nil, "tcpguard: nil handler for method: ping"},
		{"existing", handler, nil, "tcpguard: duplicate method: existing"},
		{"ping", handler, []Middleware{nil, RequireAuth}, "tcpguard: nil middleware for method: ping"},
		{"ping", handler, []Middleware{RequireAuth, invalid}, "tcpguard: middleware returned nil handler for method: ping"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			var s Server
			s.Handle("existing", handler)

			defer func() {
				if got := recover(); got != tc.want {
					t.Errorf("panic = %v, want %q", got, tc.want)
				}
				if len(s.routes) != 1 || s.routes["existing"] == nil {
					t.Error("invalid registration changed routes")
				}
			}()

			s.Handle(tc.name, tc.handler, tc.middleware...)
		})
	}
}
