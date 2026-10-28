package grpc

import (
	"context"
	"errors"
	"testing"

	"github.com/fino-io/finokit/errorx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestErrorStatus(t *testing.T) {
	cases := []struct {
		err     error
		code    codes.Code
		message string
	}{
		{errorx.Define(1, "conflict", errorx.HTTPStatus(409), errorx.GRPCCode("Aborted")).Wrap(status.Error(codes.NotFound, "secret")), codes.Aborted, "conflict"},
		{errorx.Define(2, "missing", errorx.HTTPStatus(404)).New(), codes.NotFound, "missing"},
		{context.Canceled, codes.Canceled, "request canceled"},
		{errors.New("secret"), codes.Internal, "internal server error"},
	}
	for _, tc := range cases {
		got := status.Convert(ErrorStatus(tc.err))
		if got.Code() != tc.code || got.Message() != tc.message {
			t.Fatalf("got %v, want %v %q", got, tc.code, tc.message)
		}
	}
}
