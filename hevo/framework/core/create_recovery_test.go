package core

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	httputils "github.com/hevoio/hevo-go-sdk/http_utils"
)

func TestMayHaveBeenCreated(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		err  error
		want bool
	}{
		"no error":        {nil, false},
		"network error":   {errors.New("connection reset by peer"), true},
		"timeout":         {context.DeadlineExceeded, true},
		"gateway timeout": {&httputils.ResponseError{StatusCode: http.StatusGatewayTimeout}, true},
		"server error":    {&httputils.ResponseError{StatusCode: http.StatusInternalServerError}, true},
		"bad request":     {&httputils.ResponseError{StatusCode: http.StatusBadRequest}, false},
		"rate limited":    {&httputils.ResponseError{StatusCode: http.StatusTooManyRequests}, false},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := MayHaveBeenCreated(tt.err); got != tt.want {
				t.Errorf("MayHaveBeenCreated(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestRecoveryContextWait(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		err  error
		want time.Duration
	}{
		"network error":   {errors.New("connection reset by peer"), CreateRecoveryWait},
		"gateway timeout": {&httputils.ResponseError{StatusCode: http.StatusGatewayTimeout}, CreateRecoveryWait},
		"bad gateway":     {&httputils.ResponseError{StatusCode: http.StatusBadGateway}, CreateRecoveryWait},
		"unavailable":     {&httputils.ResponseError{StatusCode: http.StatusServiceUnavailable}, CreateRecoveryWait},
		"server error":    {&httputils.ResponseError{StatusCode: http.StatusInternalServerError}, ServerErrorRecoveryWait},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := RecoveryContext(t.Context(), tt.err)
			defer cancel()

			deadline, ok := ctx.Deadline()
			if got := time.Until(deadline); !ok || got > tt.want || got < tt.want-time.Second {
				t.Errorf("RecoveryContext(%v) waits %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
