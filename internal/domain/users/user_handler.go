package users

import (
	"context"
	"database/sql"
	"log"
	"net/mail"
	"strings"

	"user-service/internal/pkg/app"
	"user-service/internal/pkg/db/redis"
	"user-service/internal/pkg/token"
	genericpb "user-service/pb/generic"
	userspb "user-service/pb/users"

	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var validRoles = map[string]bool{
	"admin":   true,
	"teacher": true,
	"student": true,
}

// UserService implements the gRPC UserService
type UserService struct {
	Db    *sql.DB
	Cache *redis.Cache
	Log   *log.Logger
	userspb.UnimplementedUserServiceServer
}

// Register creates a new user account
func (s *UserService) Register(ctx context.Context, in *userspb.RegisterInput) (*userspb.User, error) {
	repo := UserRepository{Db: s.Db}

	email := strings.TrimSpace(strings.ToLower(in.GetEmail()))
	if email == "" {
		return nil, status.Error(codes.InvalidArgument, "email is required")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid email format")
	}
	if len(in.GetPassword()) < 6 {
		return nil, status.Error(codes.InvalidArgument, "password must be at least 6 characters")
	}
	if in.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	role := in.GetRole()
	if role == "" {
		role = "student"
	}
	if !validRoles[role] {
		return nil, status.Error(codes.InvalidArgument, "role must be one of: admin, teacher, student")
	}

	exists, err := repo.EmailExists(ctx, email)
	if err != nil {
		s.Log.Printf("error checking email: %v", err)
		return nil, status.Error(codes.Internal, "failed to register")
	}
	if exists {
		return nil, status.Error(codes.AlreadyExists, "email already registered")
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(in.GetPassword()), bcrypt.DefaultCost)
	if err != nil {
		s.Log.Printf("error hashing password: %v", err)
		return nil, status.Error(codes.Internal, "failed to register")
	}

	user := &userspb.User{
		Email:            email,
		Name:             in.GetName(),
		Role:             role,
		UniversityId:     in.GetUniversityId(),
		UniversityName:   in.GetUniversityName(),
		ProgramStudiId:   in.GetProgramStudiId(),
		ProgramStudiName: in.GetProgramStudiName(),
		ClassId:          in.GetClassId(),
		ClassName:        in.GetClassName(),
		Nim:              in.GetNim(),
	}

	if err := repo.Create(ctx, user, string(hashed)); err != nil {
		s.Log.Printf("error creating user: %v", err)
		return nil, status.Error(codes.Internal, "failed to register")
	}

	return user, nil
}

// Login authenticates a user and returns a JWT
func (s *UserService) Login(ctx context.Context, in *userspb.LoginInput) (*userspb.LoginResponse, error) {
	repo := UserRepository{Db: s.Db}

	email := strings.TrimSpace(strings.ToLower(in.GetEmail()))
	if email == "" || in.GetPassword() == "" {
		return nil, status.Error(codes.InvalidArgument, "email and password are required")
	}

	user, hash, err := repo.GetByEmail(ctx, email)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.Unauthenticated, "invalid credentials")
		}
		s.Log.Printf("error fetching user: %v", err)
		return nil, status.Error(codes.Internal, "failed to login")
	}

	if !user.IsActive {
		return nil, status.Error(codes.PermissionDenied, "account is inactive")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.GetPassword())); err != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid credentials")
	}

	signed, expiresAt, err := token.Generate(user.Id, user.Email, user.Role, user.UniversityId, user.ProgramStudiId)
	if err != nil {
		s.Log.Printf("error generating token: %v", err)
		return nil, status.Error(codes.Internal, "failed to login")
	}

	return &userspb.LoginResponse{
		Token:     signed,
		User:      user,
		ExpiresAt: expiresAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

// ValidateToken verifies a JWT and returns the associated user
func (s *UserService) ValidateToken(ctx context.Context, in *userspb.ValidateTokenInput) (*userspb.ValidateTokenResponse, error) {
	claims, err := token.Parse(in.GetToken())
	if err != nil {
		return &userspb.ValidateTokenResponse{Valid: false}, nil
	}

	repo := UserRepository{Db: s.Db}
	user, err := repo.Get(ctx, claims.UserID)
	if err != nil {
		return &userspb.ValidateTokenResponse{Valid: false}, nil
	}

	return &userspb.ValidateTokenResponse{Valid: true, User: user}, nil
}

// List returns paginated users
func (s *UserService) List(ctx context.Context, in *userspb.UserListInput) (*userspb.UserList, error) {
	repo := UserRepository{Db: s.Db}

	limit := uint32(10)
	offset := uint32(0)
	keyword := ""
	orderBy := "created_at"
	sort := "DESC"

	if p := in.GetPagination(); p != nil {
		if p.Limit > 0 {
			limit = p.Limit
		}
		offset = p.Offset
		if p.Keyword != "" {
			keyword = p.Keyword
		}
		if p.Order != "" {
			orderBy = p.Order
		}
		if p.Sort != "" {
			sort = p.Sort
		}
	}

	users, count, err := repo.List(ctx, in.GetRole(), in.GetClassId(), limit, offset, keyword, orderBy, sort)
	if err != nil {
		s.Log.Printf("error listing users: %v", err)
		return nil, status.Error(codes.Internal, "failed to list users")
	}

	return &userspb.UserList{Users: users, Count: count}, nil
}

// Get returns a single user by id
func (s *UserService) Get(ctx context.Context, in *genericpb.Id) (*userspb.User, error) {
	repo := UserRepository{Db: s.Db}

	user, err := repo.Get(ctx, in.GetId())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		s.Log.Printf("error getting user: %v", err)
		return nil, status.Error(codes.Internal, "failed to get user")
	}

	return user, nil
}

// Update modifies a user's profile
func (s *UserService) Update(ctx context.Context, in *userspb.UpdateUserInput) (*userspb.User, error) {
	repo := UserRepository{Db: s.Db}

	if in.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	if in.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}
	role := in.GetRole()
	if role != "" && !validRoles[role] {
		return nil, status.Error(codes.InvalidArgument, "role must be one of: admin, teacher, student")
	}

	// fetch existing to preserve role if not provided
	existing, err := repo.Get(ctx, in.GetId())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Error(codes.Internal, "failed to update user")
	}
	if role == "" {
		role = existing.Role
	}

	userID, _ := ctx.Value(app.Ctx("user_id")).(string)

	user := &userspb.User{
		Id:               in.GetId(),
		Email:            existing.Email,
		Name:             in.GetName(),
		Role:             role,
		UniversityId:     in.GetUniversityId(),
		UniversityName:   in.GetUniversityName(),
		ProgramStudiId:   in.GetProgramStudiId(),
		ProgramStudiName: in.GetProgramStudiName(),
		ClassId:          in.GetClassId(),
		ClassName:        in.GetClassName(),
		Nim:              in.GetNim(),
		IsActive:         in.GetIsActive(),
		UpdatedBy:        userID,
	}

	if err := repo.Update(ctx, user); err != nil {
		s.Log.Printf("error updating user: %v", err)
		return nil, status.Error(codes.Internal, "failed to update user")
	}

	// return refreshed record
	updated, err := repo.Get(ctx, in.GetId())
	if err != nil {
		return user, nil
	}
	return updated, nil
}

// ChangePassword updates a user's password after validating the old one
func (s *UserService) ChangePassword(ctx context.Context, in *userspb.ChangePasswordInput) (*genericpb.BoolMessage, error) {
	repo := UserRepository{Db: s.Db}

	if in.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	if len(in.GetNewPassword()) < 6 {
		return nil, status.Error(codes.InvalidArgument, "new password must be at least 6 characters")
	}

	hash, err := repo.GetPasswordHash(ctx, in.GetId())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Error(codes.Internal, "failed to change password")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.GetOldPassword())); err != nil {
		return nil, status.Error(codes.PermissionDenied, "old password is incorrect")
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(in.GetNewPassword()), bcrypt.DefaultCost)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to change password")
	}

	if err := repo.UpdatePassword(ctx, in.GetId(), string(newHash)); err != nil {
		s.Log.Printf("error updating password: %v", err)
		return &genericpb.BoolMessage{IsTrue: false}, status.Error(codes.Internal, "failed to change password")
	}

	return &genericpb.BoolMessage{IsTrue: true}, nil
}

// Delete soft-deletes a user
func (s *UserService) Delete(ctx context.Context, in *genericpb.Id) (*genericpb.BoolMessage, error) {
	repo := UserRepository{Db: s.Db}

	if in.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	if err := repo.Delete(ctx, in.GetId()); err != nil {
		s.Log.Printf("error deleting user: %v", err)
		return &genericpb.BoolMessage{IsTrue: false}, status.Error(codes.Internal, "failed to delete user")
	}

	return &genericpb.BoolMessage{IsTrue: true}, nil
}
