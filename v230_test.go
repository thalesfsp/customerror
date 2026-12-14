// Copyright 2021 The customerror Authors. All rights reserved.
// Use of this source code is governed by a MIT
// license that can be found in the LICENSE file.

package customerror

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type v230TypedError struct {
	detail string
}

func (e *v230TypedError) Error() string {
	return "typed: " + e.detail
}

//////
// 1. Panic hazard elimination.
//////

func TestV230_NoPanicOnShortMessagesCodesAndStatusCodes(t *testing.T) {
	assert.NotPanics(t, func() {
		empty := New("")
		require.NotNil(t, empty)

		oneChar := New("x", WithErrorCode("a"), WithStatusCode(99))
		require.NotNil(t, oneChar)
		cE, ok := To(oneChar)
		require.True(t, ok)
		assert.Equal(t, "x", cE.Message)
		assert.Equal(t, "a", cE.Code)
		assert.Equal(t, 99, cE.StatusCode)

		okMsg := New("ok", WithErrorCode("k"), WithStatusCode(520))
		require.NotNil(t, okMsg)
		cE, ok = To(okMsg)
		require.True(t, ok)
		assert.Equal(t, "ok", cE.Message)
		assert.Equal(t, "k", cE.Code)
		assert.Equal(t, 520, cE.StatusCode)
		assert.Equal(t, "k: ok (520)", cE.APIError())

		// Factory.New also succeeds without panicking.
		factory := Factory("ok", WithErrorCode("x"), WithStatusCode(599))
		fromFactory := factory.New()
		require.NotNil(t, fromFactory)
		assert.Equal(t, "x: ok", fromFactory.Error())

		// Out-of-range status codes without message fall back gracefully.
		noMsg520 := New("", WithStatusCode(520))
		require.NotNil(t, noMsg520)
		assert.Equal(t, "http 520", noMsg520.Error())

		negStatus := New("ok", WithStatusCode(-1))
		require.NotNil(t, negStatus)
		assert.Equal(t, "ok (-1)", negStatus.(*CustomError).APIError())

		highStatus := New("ok", WithStatusCode(999))
		require.NotNil(t, highStatus)
		assert.Equal(t, "ok (999)", highStatus.(*CustomError).APIError())
	})
}

func TestV230_FromNilSafety(t *testing.T) {
	assert.NotPanics(t, func() {
		assert.NoError(t, From(nil))
		assert.NoError(t, From(nil, WithErrorCode("rate_limited"), WithStatusCode(http.StatusTooManyRequests)))

		var typedNil *CustomError
		assert.NoError(t, From(typedNil))
		assert.NoError(t, From(typedNil, WithField("k", "v")))
	})
}

func TestV230_NewHTTPError_AllStatusCodesSafe(t *testing.T) {
	assert.NotPanics(t, func() {
		okErr := NewHTTPError(http.StatusOK)
		require.NotNil(t, okErr)
		cE, ok := To(okErr)
		require.True(t, ok)
		assert.Equal(t, "ok", cE.Message)
		assert.Equal(t, http.StatusOK, cE.StatusCode)
		assert.Equal(t, "ok (200 - OK)", cE.APIError())

		cfErr := NewHTTPError(520)
		require.NotNil(t, cfErr)
		cE, ok = To(cfErr)
		require.True(t, ok)
		assert.Equal(t, "http 520", cE.Message)
		assert.Equal(t, 520, cE.StatusCode)
		assert.Equal(t, "http 520 (520)", cE.APIError())

		zeroErr := NewHTTPError(0)
		require.NotNil(t, zeroErr)
		assert.Equal(t, "http 0", zeroErr.Error())

		unknownErr := NewHTTPError(999)
		require.NotNil(t, unknownErr)
		assert.Equal(t, "http 999", unknownErr.Error())

		base := Factory("base", WithErrorCode("http_err"))
		fromMethod200 := base.NewHTTPError(http.StatusOK)
		require.NotNil(t, fromMethod200)
		assert.Equal(t, "http_err: ok", fromMethod200.Error())

		fromMethod520 := base.NewHTTPError(520)
		require.NotNil(t, fromMethod520)
		assert.Equal(t, "http_err: http 520", fromMethod520.Error())
	})
}

//////
// 2. Safe slog logging & concise Error() option.
//////

func TestV230_SlogLogValuer_DoesNotLeakFieldsOrCausesByDefault(t *testing.T) {
	secretErr := errors.New("postgres password=supersecret")
	internalIP := errors.New("internal-ip-10.0.0.1")

	cE := New(
		"upstream delivery failed",
		WithErrorCode("delivery_failed"),
		WithStatusCode(http.StatusBadGateway),
		WithRetryable(true),
		WithTag("smtp", "outbound"),
		WithField("api_key", "super-secret-token"),
		WithField("email", "user@example.com"),
		WithError(secretErr),
		WithErrors(internalIP),
	).(*CustomError)
	cE.SetRetried(true)

	var jsonBuf bytes.Buffer
	jsonLogger := slog.New(slog.NewJSONHandler(&jsonBuf, nil))
	jsonLogger.Error("request failed", slog.Any("error", cE))

	jsonOut := jsonBuf.String()
	assert.NotContains(t, jsonOut, "super-secret-token")
	assert.NotContains(t, jsonOut, "api_key")
	assert.NotContains(t, jsonOut, "user@example.com")
	assert.NotContains(t, jsonOut, "postgres")
	assert.NotContains(t, jsonOut, "password=supersecret")
	assert.NotContains(t, jsonOut, "internal-ip-10.0.0.1")

	var logRecord map[string]any
	require.NoError(t, json.Unmarshal(jsonBuf.Bytes(), &logRecord))

	errObj, ok := logRecord["error"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "upstream delivery failed", errObj["message"])
	assert.Equal(t, "delivery_failed", errObj["code"])
	assert.InEpsilon(t, float64(http.StatusBadGateway), errObj["statusCode"], 0.001)
	assert.Equal(t, true, errObj["retryable"])
	assert.Equal(t, true, errObj["retried"])
	assert.Equal(t, []any{"outbound", "smtp"}, errObj["tags"])
	assert.NotContains(t, errObj, "fields")
	assert.NotContains(t, errObj, "causes")

	// TextHandler also respects LogValuer without leaking.
	var textBuf bytes.Buffer
	textLogger := slog.New(slog.NewTextHandler(&textBuf, nil))
	textLogger.Error("request failed", slog.Any("error", cE))

	textOut := textBuf.String()
	assert.Contains(t, textOut, "delivery_failed")
	assert.Contains(t, textOut, "upstream delivery failed")
	assert.NotContains(t, textOut, "super-secret-token")
	assert.NotContains(t, textOut, "password=supersecret")
	assert.NotContains(t, textOut, "internal-ip-10.0.0.1")

	// Nil receiver LogValue does not panic.
	var nilCE *CustomError
	assert.NotPanics(t, func() {
		assert.Equal(t, slog.Value{}, nilCE.LogValue())
	})
}

func TestV230_SlogLogValuer_OptInFieldsAndCauses(t *testing.T) {
	cE := New(
		"failed",
		WithErrorCode("rate_limited"),
		WithField("z_key", "z_val"),
		WithField("a_key", "a_val"),
		WithError(errors.New("root cause")),
		WithErrors(errors.New("extra cause")),
	).(*CustomError)

	// Opt-in fields only.
	withFields := From(cE, WithLogFields(true)).(*CustomError)
	var fieldsBuf bytes.Buffer
	slog.New(slog.NewJSONHandler(&fieldsBuf, nil)).Info("log", slog.Any("error", withFields))

	var rec map[string]any
	require.NoError(t, json.Unmarshal(fieldsBuf.Bytes(), &rec))
	errMap := rec["error"].(map[string]any)
	fieldsMap, ok := errMap["fields"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "a_val", fieldsMap["a_key"])
	assert.Equal(t, "z_val", fieldsMap["z_key"])
	assert.NotContains(t, errMap, "causes")

	// Opt-in causes only.
	withCauses := From(cE, WithLogCauses(true)).(*CustomError)
	var causesBuf bytes.Buffer
	slog.New(slog.NewJSONHandler(&causesBuf, nil)).Info("log", slog.Any("error", withCauses))

	require.NoError(t, json.Unmarshal(causesBuf.Bytes(), &rec))
	errMap = rec["error"].(map[string]any)
	assert.Equal(t, []any{"root cause", "extra cause"}, errMap["causes"])
	assert.NotContains(t, errMap, "fields")

	// Opt-in both, plus Copy preservation.
	both := Copy(From(cE, WithLogFields(true), WithLogCauses(true)).(*CustomError), new(CustomError))
	var bothBuf bytes.Buffer
	slog.New(slog.NewJSONHandler(&bothBuf, nil)).Info("log", slog.Any("error", both))

	require.NoError(t, json.Unmarshal(bothBuf.Bytes(), &rec))
	errMap = rec["error"].(map[string]any)
	assert.Contains(t, errMap, "fields")
	assert.Contains(t, errMap, "causes")
}

func TestV230_WithConciseError(t *testing.T) {
	cause := errors.New("db password=secret")
	err := New(
		"channel unavailable",
		WithErrorCode("channel_disabled"),
		WithStatusCode(http.StatusServiceUnavailable),
		WithRetryable(true),
		WithTag("channel"),
		WithField("tenant_secret", "abc"),
		WithError(cause),
		WithConciseError(true),
	)

	assert.Equal(t, "channel unavailable", err.Error())
	assert.True(t, IsErrorCode(err, "channel_disabled"))
	assert.True(t, IsHTTPStatus(err, http.StatusServiceUnavailable))
	assert.True(t, IsRetryable(err))
	assert.ErrorIs(t, err, cause)

	cE, ok := To(err)
	require.True(t, ok)
	assert.Equal(t, "channel_disabled", cE.Code)

	// Preserved across From and Catalog.Get, and can be overridden with false.
	copied := From(err)
	assert.Equal(t, "channel unavailable", copied.Error())

	factory := Factory("unavailable", WithErrorCode("http_503"), WithConciseError(true))
	assert.Equal(t, "unavailable", factory.New().Error())
	verbose := factory.New(WithConciseError(false))
	assert.Equal(t, "http_503: unavailable", verbose.Error())

	catalog := MustNewCatalog("comm")
	catalog.MustSet("channel_disabled", "channel unavailable", WithConciseError(true), WithError(cause))
	fromCatalog := catalog.MustGet("channel_disabled")
	assert.Equal(t, "channel unavailable", fromCatalog.Error())
	assert.ErrorIs(t, fromCatalog, cause)
}

//////
// 3. Multi-cause Unwrap() []error & deep From flattening.
//////

func TestV230_MultiCauseUnwrap(t *testing.T) {
	errPermanent := errors.New("permanent failure")
	rootCause := errors.New("dial tcp timeout")
	typedCause := &v230TypedError{detail: "quota"}

	err := New(
		"dispatch failed",
		WithErrorCode("dispatch_failed"),
		WithError(rootCause),
		WithErrors(errPermanent, context.DeadlineExceeded, typedCause, nil, rootCause),
	)

	assert.ErrorIs(t, err, rootCause)
	assert.ErrorIs(t, err, errPermanent)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.ErrorIs(t, err, typedCause)

	var gotTyped *v230TypedError
	require.ErrorAs(t, err, &gotTyped)
	assert.Equal(t, "quota", gotTyped.detail)

	// Unwrap deduplicates rootCause and skips nil.
	cE := err.(*CustomError)
	unwrapped := cE.Unwrap()
	assert.Len(t, unwrapped, 4)

	// WithErrors works even without WithError.
	multiOnly := New("timed out", WithErrors(errPermanent, context.DeadlineExceeded))
	assert.ErrorIs(t, multiOnly, errPermanent)
	assert.ErrorIs(t, multiOnly, context.DeadlineExceeded)
	assert.Contains(t, multiOnly.Error(), "Original Error: permanent failure; context deadline exceeded")

	// WithIgnoreString inspects all attached causes.
	ignored := New("timed out", WithErrors(errPermanent, context.DeadlineExceeded), WithIgnoreString("deadline exceeded"))
	assert.NoError(t, ignored)

	// Factory methods do not duplicate attached causes.
	base := Factory("send")
	fromMethod := base.NewFailedToError(WithErrors(errPermanent, context.DeadlineExceeded)).(*CustomError)
	assert.Len(t, fromMethod.Unwrap(), 2)

	// Uncomparable errors do not panic in WithErrors, Is, or Copy.
	assert.NotPanics(t, func() {
		uErr := New("uncomp", WithError(uncomparableError{}), WithErrors(uncomparableError{}, errPermanent))
		assert.False(t, errors.Is(uErr, uncomparableError{}))
		assert.True(t, errors.Is(uErr, errPermanent))
		cp := Copy(uErr.(*CustomError), new(CustomError))
		assert.True(t, errors.Is(cp, errPermanent))
	})
}

func TestV230_From_DeepFlatteningAndImmutability(t *testing.T) {
	errPermanent := errors.New("permanent")
	rootCause := errors.New("socket closed")
	inner := New(
		"rate limited",
		WithErrorCode("rate_limited"),
		WithStatusCode(http.StatusTooManyRequests),
		WithRetryable(true),
		WithTag("http"),
		WithField("provider", "twilio"),
		WithError(rootCause),
		WithErrors(errPermanent, context.DeadlineExceeded),
	).(*CustomError)

	// Double-wrapped via fmt.Errorf.
	wrapped := fmt.Errorf("layer2: %w", fmt.Errorf("layer1: %w", inner))
	decorated := From(wrapped, WithField("attempt", 2))

	require.NotNil(t, decorated)
	assert.True(t, IsCustomError(decorated))
	assert.True(t, IsErrorCode(decorated, "rate_limited"))
	assert.True(t, IsHTTPStatus(decorated, http.StatusTooManyRequests))
	assert.True(t, IsRetryable(decorated))

	assert.ErrorIs(t, decorated, wrapped)
	assert.ErrorIs(t, decorated, inner)
	assert.ErrorIs(t, decorated, rootCause)
	assert.ErrorIs(t, decorated, errPermanent)
	assert.ErrorIs(t, decorated, context.DeadlineExceeded)
	assert.Contains(t, decorated.Error(), "layer2: layer1:")

	decCE, ok := To(decorated)
	require.True(t, ok)
	assert.Equal(t, []error{wrapped}, decCE.Unwrap())
	assert.Equal(t, "rate limited", decCE.Message)
	assert.True(t, decCE.Tags.Contains("http"))
	assertField(t, decCE, "provider", "twilio")
	assertField(t, decCE, "attempt", 2)

	// Immutability: original inner CustomError must remain untouched.
	_, leaked := inner.Fields.Load("attempt")
	assert.False(t, leaked, "From must never mutate inner CustomError fields")
	assert.Equal(t, "rate_limited", inner.Code)
	assert.Equal(t, rootCause, inner.Err)

	// Overrides on decorated copy do not mutate inner.
	overridden := From(wrapped, WithErrorCode("override_code"), WithRetryable(false), WithMessage("overridden"))
	ovrCE, ok := To(overridden)
	require.True(t, ok)
	assert.Equal(t, "override_code", ovrCE.Code)
	assert.Equal(t, "overridden", ovrCE.Message)
	assert.False(t, ovrCE.Retryable)
	// Note: Copy sets Retryable only when src.Retryable is true, then opts set false.
	assert.True(t, inner.Retryable)
	assert.Equal(t, "rate_limited", inner.Code)

	// Flattening across Wrap and errors.Join preserves outer sentinels too.
	outerSentinel := errors.New("outer sentinel")
	joined := errors.Join(outerSentinel, inner)
	fromJoined := From(joined, WithField("via", "join"))
	assert.True(t, IsErrorCode(fromJoined, "rate_limited"))
	assert.True(t, IsRetryable(fromJoined))
	assert.ErrorIs(t, fromJoined, outerSentinel)
	assert.ErrorIs(t, fromJoined, inner)

	wrappedViaWrap := Wrap(outerSentinel, inner)
	fromWrap := From(wrappedViaWrap, WithField("via", "wrap"))
	assert.True(t, IsErrorCode(fromWrap, "rate_limited"))
	assert.ErrorIs(t, fromWrap, outerSentinel)
	assert.ErrorIs(t, fromWrap, inner)

	// Ignore options fire safely on flattened From.
	assert.NoError(t, From(wrapped, WithIgnoreString("rate limited")))
}

//////
// 4. Case-preserving error codes.
//////

func TestV230_Catalog_CasePreservingErrorCodes(t *testing.T) {
	codes := []string{
		"rate_limited",
		"not_found",
		"channel_disabled",
		"http_503",
		"AbCd_123",
		"USER_NOT_FOUND",
	}

	c := MustNewCatalog("communicator")

	for _, code := range codes {
		ec, err := NewErrorCode(code)
		require.NoError(t, err, "expected %q to be valid", code)
		assert.Equal(t, code, ec.String())

		storedCode, err := c.Set(code, "message for "+code)
		require.NoError(t, err)
		assert.Equal(t, code, storedCode)

		entry, err := c.Get(code)
		require.NoError(t, err)
		assert.Equal(t, code, entry.Code)
		assert.True(t, IsErrorCode(entry, code))
		assert.True(t, strings.HasPrefix(entry.Error(), code+": "))

		raw, err := json.Marshal(entry)
		require.NoError(t, err)
		var decoded map[string]any
		require.NoError(t, json.Unmarshal(raw, &decoded))
		assert.Equal(t, code, decoded["code"])
	}

	// Lookup is case-exact (lowercase entry is not stored under uppercase).
	_, err := c.Get("RATE_LIMITED")
	assert.ErrorIs(t, err, ErrCatalogErrorNotFound)

	// Catalog MarshalJSON preserves exact code casing.
	catJSON, err := json.Marshal(c)
	require.NoError(t, err)
	var catDecoded struct {
		Name         string                    `json:"name"`
		CustomErrors map[string]map[string]any `json:"custom_errors"`
	}
	require.NoError(t, json.Unmarshal(catJSON, &catDecoded))
	for _, code := range codes {
		entry, exists := catDecoded.CustomErrors[code]
		require.True(t, exists, "expected catalog JSON to contain key %q", code)
		assert.Equal(t, code, entry["code"])
	}

	// Invalid codes still fail validation.
	for _, bad := range []string{"", "bad code!", "rate-limited", "a.b"} {
		_, err = NewErrorCode(bad)
		assert.ErrorIs(t, err, ErrErrorCodeInvalidCode)
	}
}
