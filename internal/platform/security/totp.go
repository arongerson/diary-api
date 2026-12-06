package security

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/hotp"
	"github.com/pquerna/otp/totp"
)

const (
	TOTPPeriod     = 30
	TOTPSecretSize = 20
)

type TOTPEnrollment struct {
	Secret     string
	OTPAuthURL string
	QRCode     string
}

type TOTPManager struct {
	issuer string
}

func NewTOTPManager(
	issuer string,
) (*TOTPManager, error) {

	issuer = strings.TrimSpace(issuer)

	if issuer == "" {
		return nil, errors.New(
			"TOTP issuer is required",
		)
	}

	return &TOTPManager{
		issuer: issuer,
	}, nil
}

func (m *TOTPManager) Generate(
	accountName string,
) (*TOTPEnrollment, error) {

	if strings.TrimSpace(accountName) == "" {
		return nil, errors.New(
			"TOTP account name is required",
		)
	}

	key, err := totp.Generate(
		totp.GenerateOpts{
			Issuer:      m.issuer,
			AccountName: accountName,
			Period:      TOTPPeriod,
			SecretSize:  TOTPSecretSize,
			Digits:      otp.DigitsSix,
			Algorithm:   otp.AlgorithmSHA1,
		},
	)

	if err != nil {
		return nil, err
	}

	image, err := key.Image(256, 256)

	if err != nil {
		return nil, err
	}

	var buffer bytes.Buffer

	if err := png.Encode(
		&buffer,
		image,
	); err != nil {

		return nil, err
	}

	return &TOTPEnrollment{
		Secret:     key.Secret(),
		OTPAuthURL: key.URL(),
		QRCode: "data:image/png;base64," +
			base64.StdEncoding.EncodeToString(
				buffer.Bytes(),
			),
	}, nil
}

func (m *TOTPManager) Validate(
	secret string,
	code string,
	now time.Time,
) (int64, bool, error) {

	if len(code) != 6 {
		return 0, false, nil
	}

	for _, character := range code {
		if character < '0' || character > '9' {
			return 0, false, nil
		}
	}

	currentStep := now.Unix() / TOTPPeriod

	if currentStep < 1 {
		return 0, false, errors.New(
			"invalid TOTP timestamp",
		)
	}

	options := hotp.ValidateOpts{
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	}

	steps := []int64{
		currentStep,
		currentStep - 1,
		currentStep + 1,
	}

	var matchedStep int64
	matched := false

	for _, step := range steps {

		valid, err := hotp.ValidateCustom(
			code,
			uint64(step),
			secret,
			options,
		)

		if err != nil {
			return 0, false, err
		}

		if valid && (!matched || step > matchedStep) {
			matchedStep = step
			matched = true
		}
	}

	return matchedStep, matched, nil
}
