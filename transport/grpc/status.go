package grpc

import (
	"context"
	"errors"
	"net/http"

	"github.com/fino-io/finokit/errorx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ErrorStatus converts an application error into a safe gRPC status.
func ErrorStatus(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(interface{ GRPCStatus() *status.Status }); ok {
		return err
	}
	if e, ok := errorx.From(err); ok {
		code := grpcCode(e.GRPCCode(), e.StatusCode())
		return status.Error(code, e.Message())
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	}
	if code, ok := CodeFromCoreError(err); ok {
		return status.Error(code, err.Error())
	}
	return status.Error(codes.Internal, "internal server error")
}

func grpcCode(name string, httpStatus int) codes.Code {
	for code := codes.Canceled; code <= codes.Unauthenticated; code++ {
		if code.String() == name {
			return code
		}
	}
	switch httpStatus {
	case http.StatusBadRequest:
		return codes.InvalidArgument
	case http.StatusUnauthorized:
		return codes.Unauthenticated
	case http.StatusForbidden:
		return codes.PermissionDenied
	case http.StatusNotFound:
		return codes.NotFound
	case http.StatusConflict:
		return codes.AlreadyExists
	case http.StatusPreconditionFailed:
		return codes.FailedPrecondition
	case http.StatusTooManyRequests:
		return codes.ResourceExhausted
	case http.StatusNotImplemented:
		return codes.Unimplemented
	case http.StatusServiceUnavailable, http.StatusBadGateway:
		return codes.Unavailable
	case http.StatusGatewayTimeout:
		return codes.DeadlineExceeded
	default:
		return codes.Internal
	}
}
