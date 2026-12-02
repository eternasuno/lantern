package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/eternasuno/lantern/internal/domain"
)

// Each setting group is one JSON column. Stored documents are written only
// after domain validation, so a document that fails decoding, misses a
// required field, or that validation would reject or rewrite is corrupt data:
// an internal persistence failure, never a bad request.

type storedBrowserless struct {
	URL              *string `json:"url"`
	Token            *string `json:"token,omitempty"`
	ResidentialProxy *bool   `json:"residentialProxy"`
}

type storedSMTP struct {
	SenderEmail *string `json:"senderEmail"`
	Host        *string `json:"host"`
	Port        *int    `json:"port"`
	Security    *string `json:"security"`
	User        *string `json:"user,omitempty"`
	Password    *string `json:"password,omitempty"`
}

type storedKindle struct {
	Email    *string               `json:"email"`
	Language *string               `json:"language"`
	Schedule *storedKindleSchedule `json:"schedule,omitempty"`
}

type storedKindleSchedule struct {
	Hour     *int    `json:"hour"`
	Minute   *int    `json:"minute"`
	Timezone *string `json:"timezone"`
}

const missingRequiredField = "missing required field"

var errDuplicateField = errors.New("duplicate field")

func corruptSetting(group, reason string) error {
	return domain.NewError(domain.ErrSettingRepositoryError, fmt.Errorf("stored %s settings are invalid: %s", group, reason))
}

// decodeSetting rejects duplicate fields, unknown fields, and trailing data.
// A NULL column decodes to nil (group not configured).
func decodeSetting[T any](group string, raw sql.NullString) (*T, error) {
	if !raw.Valid {
		return nil, nil
	}

	tokens := json.NewDecoder(strings.NewReader(raw.String))
	tokens.UseNumber()
	if err := checkSettingValue(tokens); err != nil {
		return nil, corruptSetting(group, settingDecodeReason(err))
	}

	decoder := json.NewDecoder(strings.NewReader(raw.String))
	decoder.DisallowUnknownFields()

	var value T
	if err := decoder.Decode(&value); err != nil {
		return nil, corruptSetting(group, settingDecodeReason(err))
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, corruptSetting(group, "trailing data")
	}

	return &value, nil
}

func checkSettingValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}

	switch token {
	case json.Delim('{'):
		return checkSettingObject(decoder)
	case json.Delim('['):
		for decoder.More() {
			if err := checkSettingValue(decoder); err != nil {
				return err
			}
		}

		_, err := decoder.Token()

		return err
	}

	return nil
}

func checkSettingObject(decoder *json.Decoder) error {
	var keys []string
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}

		// At an object member boundary, Token returns either a string key or an error.
		key := token.(string)
		if slices.ContainsFunc(keys, func(seen string) bool {
			return strings.EqualFold(seen, key)
		}) {
			return errDuplicateField
		}

		keys = append(keys, key)
		if err := checkSettingValue(decoder); err != nil {
			return err
		}
	}

	_, err := decoder.Token()

	return err
}

func settingDecodeReason(err error) string {
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.Is(err, errDuplicateField):
		return "duplicate field"
	case errors.As(err, &wrongType):
		return "wrong field type"
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return "unknown field"
	default:
		return "malformed JSON"
	}
}

func encodeSetting(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}

	return string(encoded), nil
}

func requireCanonical[T any](group string, stored T, validate func(T) (T, error)) error {
	validated, err := validate(stored)
	if err != nil || !reflect.DeepEqual(stored, validated) {
		return corruptSetting(group, "not canonical")
	}

	return nil
}

func browserlessFromColumn(raw sql.NullString) (*domain.BrowserlessSettings, error) {
	stored, err := decodeSetting[storedBrowserless]("browserless", raw)
	if err != nil || stored == nil {
		return nil, err
	}

	if stored.URL == nil || stored.ResidentialProxy == nil {
		return nil, corruptSetting("browserless", missingRequiredField)
	}

	settings := domain.BrowserlessSettings{URL: *stored.URL, Token: stored.Token, ResidentialProxy: *stored.ResidentialProxy}
	if err := requireCanonical("browserless", settings, domain.ValidateBrowserlessSettings); err != nil {
		return nil, err
	}

	return &settings, nil
}

func browserlessToStored(s domain.BrowserlessSettings) any {
	return storedBrowserless{URL: &s.URL, Token: s.Token, ResidentialProxy: &s.ResidentialProxy}
}

func smtpFromColumn(raw sql.NullString) (*domain.SMTPSettings, error) {
	stored, err := decodeSetting[storedSMTP]("smtp", raw)
	if err != nil || stored == nil {
		return nil, err
	}

	if stored.SenderEmail == nil || stored.Host == nil || stored.Port == nil || stored.Security == nil {
		return nil, corruptSetting("smtp", missingRequiredField)
	}

	settings := domain.SMTPSettings{
		SenderEmail: *stored.SenderEmail,
		Host:        *stored.Host,
		Port:        *stored.Port,
		Security:    domain.SMTPSecurity(*stored.Security),
		User:        stored.User,
		Password:    stored.Password,
	}
	if err := requireCanonical("smtp", settings, domain.ValidateSMTPSettings); err != nil {
		return nil, err
	}

	return &settings, nil
}

func smtpToStored(s domain.SMTPSettings) any {
	security := string(s.Security)

	return storedSMTP{SenderEmail: &s.SenderEmail, Host: &s.Host, Port: &s.Port, Security: &security, User: s.User, Password: s.Password}
}

func kindleFromColumn(raw sql.NullString) (*domain.KindleSettings, error) {
	stored, err := decodeSetting[storedKindle]("kindle", raw)
	if err != nil || stored == nil {
		return nil, err
	}

	if stored.Email == nil || stored.Language == nil {
		return nil, corruptSetting("kindle", missingRequiredField)
	}

	settings := domain.KindleSettings{KindleEmail: *stored.Email, Language: domain.KindleLanguage(*stored.Language)}
	if stored.Schedule != nil {
		schedule := stored.Schedule
		if schedule.Hour == nil || schedule.Minute == nil || schedule.Timezone == nil {
			return nil, corruptSetting("kindle", missingRequiredField)
		}

		settings.Schedule = &domain.KindleSchedule{Hour: *schedule.Hour, Minute: *schedule.Minute, Timezone: *schedule.Timezone}
	}

	if err := requireCanonical("kindle", settings, domain.ValidateKindleSettings); err != nil {
		return nil, err
	}

	return &settings, nil
}

// kindleToStored omits NextSendAt: the next send time is runtime state kept in
// kindle_schedule.
func kindleToStored(k domain.KindleSettings) any {
	language := string(k.Language)
	stored := storedKindle{Email: &k.KindleEmail, Language: &language}
	if k.Schedule != nil {
		schedule := *k.Schedule
		stored.Schedule = &storedKindleSchedule{Hour: &schedule.Hour, Minute: &schedule.Minute, Timezone: &schedule.Timezone}
	}

	return stored
}
