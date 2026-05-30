package middleware

import (
	"context"
	"strings"

	"user-service/internal/pkg/app"
	"user-service/internal/pkg/token"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type Context struct{}

// publicMethods do not require authentication
var publicMethods = map[string]bool{
	"/users.UserService/Register":      true,
	"/users.UserService/Login":         true,
	"/users.UserService/ValidateToken": true,
}

// Unary interceptor
func (a *Context) Unary() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		ctx = a.enrich(ctx)
		// All user-service methods are allowed; auth enrichment is best-effort.
		// Authorization for protected actions is handled in the service layer.
		_ = publicMethods[info.FullMethod]
		return handler(ctx, req)
	}
}

// Stream interceptor
func (a *Context) Stream() grpc.StreamServerInterceptor {
	return func(
		srv interface{},
		stream grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		return handler(srv, stream)
	}
}

// enrich extracts identity from a bearer token or metadata and adds it to context.
func (a *Context) enrich(ctx context.Context) context.Context {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx
	}

	// Try Authorization bearer token first
	if auth := md.Get("authorization"); len(auth) > 0 {
		raw := strings.TrimPrefix(auth[0], "Bearer ")
		raw = strings.TrimPrefix(raw, "bearer ")
		if claims, err := token.Parse(strings.TrimSpace(raw)); err == nil {
			ctx = context.WithValue(ctx, app.Ctx("user_id"), claims.UserID)
			ctx = context.WithValue(ctx, app.Ctx("role"), claims.Role)
			ctx = context.WithValue(ctx, app.Ctx("university_id"), claims.UniversityID)
			ctx = context.WithValue(ctx, app.Ctx("program_studi_id"), claims.ProgramStudiID)
			return ctx
		}
	}

	// Fall back to plain metadata headers (gateway forwards these)
	if v := md.Get("user_id"); len(v) > 0 {
		ctx = context.WithValue(ctx, app.Ctx("user_id"), v[0])
	}
	if v := md.Get("role"); len(v) > 0 {
		ctx = context.WithValue(ctx, app.Ctx("role"), v[0])
	}
	if v := md.Get("university_id"); len(v) > 0 {
		ctx = context.WithValue(ctx, app.Ctx("university_id"), v[0])
	}
	if v := md.Get("program_studi_id"); len(v) > 0 {
		ctx = context.WithValue(ctx, app.Ctx("program_studi_id"), v[0])
	}

	return ctx
}
