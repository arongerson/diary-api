package service

import "context"

func hashPassword(ctx context.Context, h interface{ Hash(string) (string, error) }, password string) (string, error) {
	if v, ok := h.(interface {
		HashContext(context.Context, string) (string, error)
	}); ok {
		return v.HashContext(ctx, password)
	}
	return h.Hash(password)
}
func verifyPassword(ctx context.Context, h interface {
	Verify(string, string) (bool, error)
}, password, hash string) (bool, error) {
	if v, ok := h.(interface {
		VerifyContext(context.Context, string, string) (bool, error)
	}); ok {
		return v.VerifyContext(ctx, password, hash)
	}
	return h.Verify(password, hash)
}
