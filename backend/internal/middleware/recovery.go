// Package middleware provides HTTP middleware for the Sentinel API server.
package middleware

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"go.uber.org/zap"
)

// Recovery recovers from panics in downstream handlers, logs the stack trace,
// and returns a 500 response so a single failing request cannot crash the process.
func Recovery(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("panic recovered",
						// Panic messages may include request payloads or credentials;
						// log the value's type and stack without serializing the value.
						zap.String("panic_type", fmt.Sprintf("%T", rec)),
						zap.ByteString("stack", debug.Stack()),
					)
					// Panic values can contain request data or credentials. Keep the
					// detailed cause in server logs and return a generic client error.
					http.Error(writer, "internal server error", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(writer, request)
		})
	}
}
