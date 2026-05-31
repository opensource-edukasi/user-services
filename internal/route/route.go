package route

import (
	"database/sql"
	"log"

	"google.golang.org/grpc"

	usersDomain "user-service/internal/domain/users"
	"user-service/internal/pkg/db/redis"
	userspb "user-service/pb/users"
)

// GrpcRoute registers all gRPC services
func GrpcRoute(grpcServer *grpc.Server, db *sql.DB, log *log.Logger, cache *redis.Cache) {
	userServer := usersDomain.UserService{Db: db, Cache: cache, Log: log}
	userspb.RegisterUserServiceServer(grpcServer, &userServer)
}
