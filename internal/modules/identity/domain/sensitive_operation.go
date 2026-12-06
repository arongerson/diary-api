package domain

import "context"

type sensitiveOperationKey struct{}

func WithTOTPCode(
	ctx context.Context,
	code string,
) context.Context {

	return context.WithValue(
		ctx,
		sensitiveOperationKey{},
		code,
	)
}

func TOTPCodeFromContext(
	ctx context.Context,
) string {

	code, _ := ctx.Value(
		sensitiveOperationKey{},
	).(string)

	return code
}
