// Copyright 2021 The customerror Authors. All rights reserved.
// Use of this source code is governed by a MIT
// license that can be found in the LICENSE file.

package customerror

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	shouldWork               = "Should work"
	occurredMessage          = "An error occurred"
	failedCreateSomethingMsg = "Failed to create something"
	code                     = "E1010"
	statusCode               = http.StatusNotFound
)

var (
	ErrFailedToReachServer        = errors.New("failed to reach servers")
	ErrFailedToReachServerDeep    = fmt.Errorf("%s. %w", ErrFailedToReachServer, errors.New("servers are broken"))
	ErrFailedToReachServerDeepRev = fmt.Errorf("%s. %w", errors.New("servers are broken"), ErrFailedToReachServer)
)

func TestNewLowLevel(t *testing.T) {
	type args struct {
		message string
		opts    []Option
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "should work - with message",
			args: args{message: failedCreateSomethingMsg, opts: nil},
			want: failedCreateSomethingMsg,
		},
		{
			name: "should work - with message, and code",
			args: args{
				message: failedCreateSomethingMsg,
				opts:    []Option{WithErrorCode(code)},
			},
			want: "E1010: Failed to create something",
		},
		{
			name: "should work - with message, and error",
			args: args{
				message: failedCreateSomethingMsg,
				opts:    []Option{WithError(ErrFailedToReachServer)},
			},
			want: "Failed to create something. Original Error: Failed to reach servers",
		},
		{
			name: "should work - with message, and deep error",
			args: args{
				message: failedCreateSomethingMsg,
				opts:    []Option{WithError(ErrFailedToReachServerDeep)},
			},
			want: "Failed to create something. Original Error: Failed to reach servers. Servers are broken",
		},
		{
			name: "should work - with message, and status code",
			args: args{
				message: failedCreateSomethingMsg,
				opts:    []Option{WithStatusCode(statusCode)},
			},
			want: "Failed to create something",
		},
		{
			name: "should work - with message, code, and error",
			args: args{
				message: failedCreateSomethingMsg,
				opts:    []Option{WithErrorCode(code), WithError(ErrFailedToReachServer)},
			},
			want: "E1010: Failed to create something. Original Error: Failed to reach servers",
		},
		{
			name: "should work - with message, code, error, and deep error",
			args: args{
				message: failedCreateSomethingMsg,
				opts:    []Option{WithErrorCode(code), WithError(ErrFailedToReachServerDeep)},
			},
			want: "E1010: Failed to create something. Original Error: Failed to reach servers. Servers are broken",
		},
		{
			name: "should work - with message, code, error, deep error, and status code",
			args: args{
				message: failedCreateSomethingMsg,
				opts:    []Option{WithErrorCode(code), WithError(ErrFailedToReachServerDeep), WithStatusCode(statusCode)},
			},
			want: "E1010: Failed to create something. Original Error: Failed to reach servers. Servers are broken",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := New(tt.args.message, tt.args.opts...)

			if !strings.EqualFold(got.Error(), tt.want) {
				t.Errorf("NewLowLevel() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuiltin(t *testing.T) {
	ErrFailedToCreateFile := NewFailedToError("create file", WithErrorCode(code))
	ErrInvalidPath := NewInvalidError("path", WithErrorCode(code))
	ErrMissingPath := NewMissingError("path", WithErrorCode(code))
	ErrRequiredPath := NewRequiredError("path is", WithErrorCode(code))
	ErrNotFound := NewHTTPError(http.StatusNotFound, WithErrorCode(code))

	testFunc := func(e error) error { return e }

	type args struct {
		err error
	}
	tests := []struct {
		args               args
		expectedCode       string
		expectedStatusCode int
		name               string
		want               string
		wantAs             string
	}{
		{
			name:               "Should work - ErrFailedToCreateFile",
			expectedCode:       code,
			expectedStatusCode: http.StatusInternalServerError,
			args: args{
				err: ErrFailedToCreateFile,
			},
			want:   "create file",
			wantAs: "create file",
		},
		{
			name:               "Should work - ErrInvalidPath",
			expectedCode:       code,
			expectedStatusCode: http.StatusBadRequest,
			args: args{
				err: ErrInvalidPath,
			},
			want:   "invalid path",
			wantAs: "invalid path",
		},
		{
			name:               "Should work - ErrMissingPath",
			expectedCode:       code,
			expectedStatusCode: http.StatusBadRequest,
			args: args{
				err: ErrMissingPath,
			},
			want:   "missing path",
			wantAs: "missing path",
		},
		{
			name:               "Should work - ErrRequiredPath",
			expectedCode:       code,
			expectedStatusCode: http.StatusBadRequest,
			args: args{
				err: ErrRequiredPath,
			},
			want:   "path is required",
			wantAs: "path is required",
		},
		{
			name:               "Should work - ErrNotFound",
			expectedCode:       code,
			expectedStatusCode: http.StatusNotFound,
			args: args{
				err: ErrNotFound,
			},
			want:   "not found",
			wantAs: "not found",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testFunc(tt.args.err)

			if !errors.Is(err, tt.args.err) {
				t.Errorf("Expected error to be (is) %v, got %v", tt.args.err, err)
			}

			errWrapped := fmt.Errorf("Wrapped %w", err)
			if !errors.Is(errWrapped, tt.args.err) {
				t.Errorf("Expected error to be (is - wrapped) %v, got %v", tt.args.err, errWrapped)
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf(`Expected message to be "%v", got "%v"`, tt.want, err)
			}

			errAs, ok := errors.AsType[*CustomError](err)
			if ok {
				if !strings.Contains(errAs.Message, tt.wantAs) {
					t.Errorf(`Expected message to be (As)"%v", got "%v"`, tt.wantAs, errAs.Message)
				}

				if errAs.Code != tt.expectedCode {
					t.Errorf(`Expected code to be "%v", got "%v"`, tt.expectedCode, errAs.Code)
				}

				if errAs.StatusCode != tt.expectedStatusCode {
					t.Errorf(`Expected status code to be "%d", got "%d"`, tt.expectedStatusCode, errAs.StatusCode)
				}

				if errAs.APIError() == "" {
					t.Errorf(`Expected APIError to be empty, got "%v"`, errAs.APIError())
				}
			}
		})
	}
}

func TestCustomError_Unwrap(t *testing.T) {
	type fields struct {
		Code       string
		Err        error
		Message    string
		StatusCode int
	}
	tests := []struct {
		name    string
		fields  fields
		wantErr bool
		want    string
	}{
		{
			name: shouldWork,
			fields: fields{
				Code:       "",
				Err:        errors.New("Wrapped error"),
				Message:    "Main error",
				StatusCode: 0,
			},
			wantErr: true,
			want:    "Wrapped error",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cE := &CustomError{
				Code:               tt.fields.Code,
				Err:                tt.fields.Err,
				Fields:             nil,
				Message:            tt.fields.Message,
				LanguageMessageMap: nil,
				Retryable:          false,
				Retried:            false,
				StatusCode:         tt.fields.StatusCode,
				Tags:               nil,
				causes:             nil,
				conciseError:       false,
				ignore:             false,
				language:           "",
				logCauses:          false,
				logFields:          false,
			}
			errs := cE.Unwrap()

			if (len(errs) > 0) != tt.wantErr {
				t.Errorf("CustomError.Unwrap() error = %v, wantErr %v", errs, tt.wantErr)
			}

			if len(errs) != 1 || errs[0].Error() != tt.want {
				t.Errorf("CustomError.Unwrap() message = %v, want %v", errs, tt.want)
			}
		})
	}
}

func TestNew_deepNestedErrors(t *testing.T) {
	expectedErrMsg := "custom message. Original Error: layer 3. layer 2. layer 1"

	layer1 := errors.New("layer 1")

	layer2 := fmt.Errorf("layer 2. %w", layer1)

	layer3 := fmt.Errorf("layer 3. %w", layer2)

	ErrLayered := New("custom message", WithError(layer3))
	if ErrLayered.Error() != expectedErrMsg {
		t.Errorf("CustomError deep nested errors got %s, want %s", ErrLayered, expectedErrMsg)
	}

	testFunc := func() error { return ErrLayered }

	errLayered := testFunc()

	if !errors.Is(errLayered, ErrLayered) {
		t.Errorf("Expected %v be ErrLayered", errLayered)
	}

	errSome := errors.New("Some error")

	errWrapped := Wrap(errLayered, errSome)

	if !errors.Is(errWrapped, ErrLayered) {
		t.Errorf("Expected %v be ErrLayered", errWrapped)
	}

	expectedErrWrappedMsg := "custom message. Original Error: layer 3. layer 2. layer 1. Wrapped Error(s): Some error"

	if errWrapped.Error() != expectedErrWrappedMsg {
		t.Errorf("Expected %v to be %s", errWrapped.Error(), expectedErrWrappedMsg)
	}
}

func TestWrap(t *testing.T) {
	expectedErrMsg := "custom message. Original Error: layer 3. layer 2. layer 1"

	layer1 := errors.New("layer 1")

	layer2 := fmt.Errorf("layer 2. %w", layer1)

	layer3 := fmt.Errorf("layer 3. %w", layer2)

	ErrLayered := New("custom message", WithError(layer3))
	if ErrLayered.Error() != expectedErrMsg {
		t.Errorf("Wrap got %s, want %s", ErrLayered, expectedErrMsg)
	}

	testFunc := func() error { return ErrLayered }

	errLayered := testFunc()

	if !errors.Is(errLayered, ErrLayered) {
		t.Errorf("Wrap Is got %s, want %s", errLayered, ErrLayered)
	}

	errSome := errors.New("Some error")

	if !errors.Is(Wrap(errLayered, errSome), ErrLayered) {
		t.Errorf("Wrap Is got %s, want %s", errSome, ErrLayered)
	}
}

// Test New does not panic on empty/short messages in v2.3.0+.
func TestNew_InvalidCustomError(t *testing.T) {
	t.Setenv("CUSTOMERROR_ENVIRONMENT", "testing")

	assert.NotPanics(t, func() {
		err := New("")
		assert.NotNil(t, err)
	})
}

func Test_CustomError_MarshalJSON(t *testing.T) {
	fields := sync.Map{}
	fields.Store("field1", "value1")
	fields.Store("field2", 2)

	tests := []struct {
		name     string
		cE       *CustomError
		expected string
	}{
		{
			name: "with all fields",
			cE: &CustomError{
				Code:               code,
				Err:                errors.New("Some error"),
				Fields:             &fields,
				Message:            occurredMessage,
				LanguageMessageMap: nil,
				Retryable:          false,
				Retried:            false,
				StatusCode:         http.StatusBadRequest,
				Tags:               newSet("tag1", "tag2"),
				causes:             nil,
				conciseError:       false,
				ignore:             false,
				language:           "",
				logCauses:          false,
				logFields:          false,
			},
			expected: `{"code":"E1010","field1":"value1","field2":2,"message":"An error occurred. Original Error: Some error","statusCode":400,"tags":["tag1","tag2"]}`,
		},
		{
			name: "with message only",
			cE: &CustomError{
				Code:               "",
				Err:                nil,
				Fields:             nil,
				Message:            occurredMessage,
				LanguageMessageMap: nil,
				Retryable:          false,
				Retried:            false,
				StatusCode:         0,
				Tags:               nil,
				causes:             nil,
				conciseError:       false,
				ignore:             false,
				language:           "",
				logCauses:          false,
				logFields:          false,
			},
			expected: `{"message":"An error occurred"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := json.Marshal(tt.cE)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, string(b))
		})
	}
}

func Test_CustomError_Error(t *testing.T) {
	fields := sync.Map{}
	fields.Store("field1", "value1")
	fields.Store("field2", 2)

	tests := []struct {
		name     string
		cE       *CustomError
		expected []string
	}{
		{
			name: "with all fields",
			cE: &CustomError{
				Code:               code,
				Err:                errors.New("Some error"),
				Fields:             &fields,
				Message:            occurredMessage,
				LanguageMessageMap: nil,
				Retryable:          false,
				Retried:            false,
				StatusCode:         http.StatusBadRequest,
				Tags:               newSet("tag1", "tag2"),
				causes:             nil,
				conciseError:       false,
				ignore:             false,
				language:           "",
				logCauses:          false,
				logFields:          false,
			},
			expected: []string{code, occurredMessage, "Original Error: Some error", "Tags", "tag1", "tag2", "Fields:", "field1=value1", "field2=2"},
		},
		{
			name: "with message only",
			cE: &CustomError{
				Code:               "",
				Err:                nil,
				Fields:             nil,
				Message:            occurredMessage,
				LanguageMessageMap: nil,
				Retryable:          false,
				Retried:            false,
				StatusCode:         0,
				Tags:               nil,
				causes:             nil,
				conciseError:       false,
				ignore:             false,
				language:           "",
				logCauses:          false,
				logFields:          false,
			},
			expected: []string{occurredMessage},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, e := range tt.expected {
				assert.True(t, strings.Contains(tt.cE.Error(), e))
			}
		})
	}
}

func Test_CustomError_String(t *testing.T) {
	s := newSet("tag1", "tag2")

	expected := "tag1, tag2"

	assert.Equal(t, expected, s.String())
}

func Test_From(t *testing.T) {
	// Helper function that receives a "throw" custom error and return it as an
	// error.
	throwIt := func(err error) error {
		return err
	}

	// Create a custom error that will be modified later.
	cE := New(occurredMessage, WithErrorCode(code), WithStatusCode(http.StatusBadRequest))

	// Simulate throwing it.
	err := throwIt(cE)

	// Ensure the message.
	assert.Equal(t, "E1010: An error occurred", cE.Error())

	// Modify the error.
	newErr := From(err, WithErrorCode("E1011"))

	// Ensure changes are applied.
	assert.Equal(t, "E1011: An error occurred", newErr.Error())

	nreErr2 := From(errors.New("Some error"), WithErrorCode("E1012"))

	assert.Equal(t, "E1012: Some error. Original Error: Some error", nreErr2.Error())
}
