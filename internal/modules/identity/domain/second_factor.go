package domain

type SecondFactor struct {
	TOTPCode     string
	RecoveryCode string
}

func (f SecondFactor) Validate() error {

	if f.TOTPCode == "" &&
		f.RecoveryCode == "" {

		return ErrTOTPRequired
	}

	if f.TOTPCode != "" &&
		f.RecoveryCode != "" {

		return ErrInvalidSecondFactor
	}

	return nil
}

func (f SecondFactor) UsesRecoveryCode() bool {
	return f.RecoveryCode != ""
}
