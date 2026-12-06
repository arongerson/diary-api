package dto

type TOTPSetupRequest struct {
	CurrentPassword string `json:"currentPassword"`
}

type TOTPEnableRequest struct {
	CurrentPassword string `json:"currentPassword"`
	Code            string `json:"code"`
}

type TOTPSetupResponse struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpAuthUrl"`
	QRCode     string `json:"qrCode"`
}

type LoginChallengeResponse struct {
	TwoFactorRequired bool   `json:"twoFactorRequired"`
	ChallengeToken    string `json:"challengeToken"`
	ExpiresIn         int64  `json:"expiresIn"`
}

type VerifyLoginChallengeRequest struct {
	ChallengeToken string `json:"challengeToken"`
	Code           string `json:"code"`
	RecoveryCode   string `json:"recoveryCode"`
}

type TOTPDisableRequest struct {
	CurrentPassword string `json:"currentPassword"`
	Code            string `json:"code"`
	RecoveryCode    string `json:"recoveryCode"`
}

type RecoveryCodesResponse struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

type RecoveryCodeStatusResponse struct {
	Remaining int64 `json:"remaining"`
}

type RegenerateRecoveryCodesRequest struct {
	CurrentPassword string `json:"currentPassword"`
	TOTPCode        string `json:"totpCode"`
}
