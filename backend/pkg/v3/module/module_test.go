package module_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

type echoReq struct {
	Message string `json:"message"`
}

type echoResp struct {
	Message string `json:"message"`
}

func TestOp_RoundTripsTypedRequestResponse(t *testing.T) {
	op := module.Op("demo.echo", func(_ context.Context, req echoReq) (echoResp, error) {
		return echoResp{Message: req.Message}, nil
	})

	if op.Name != "demo.echo" {
		t.Fatalf("Name = %q, want %q", op.Name, "demo.echo")
	}

	out, err := op.Invoke(context.Background(), []byte(`{"message":"hi"}`))
	if err != nil {
		t.Fatalf("Invoke returned error: %v", err)
	}
	if string(out) != `{"message":"hi"}` {
		t.Fatalf("Invoke output = %s, want %s", out, `{"message":"hi"}`)
	}
}

func TestOp_MalformedPayloadReturnsInvalidRequest(t *testing.T) {
	op := module.Op("demo.echo", func(_ context.Context, req echoReq) (echoResp, error) {
		return echoResp{Message: req.Message}, nil
	})

	_, err := op.Invoke(context.Background(), []byte(`not json`))
	if err == nil {
		t.Fatal("expected an error for malformed payload, got nil")
	}
	if !errors.Is(err, module.ErrInvalidRequest) {
		t.Fatalf("error = %v, want it to wrap ErrInvalidRequest", err)
	}
}

func TestOp_HandlerErrorPassesThrough(t *testing.T) {
	sentinel := errors.New("boom")
	op := module.Op("demo.echo", func(_ context.Context, _ echoReq) (echoResp, error) {
		return echoResp{}, sentinel
	})

	_, err := op.Invoke(context.Background(), []byte(`{}`))
	if !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want it to wrap the handler's own error", err)
	}
}

func TestOp_CarriesReqAndRespTypesForReflection(t *testing.T) {
	op := module.Op("demo.echo", func(_ context.Context, req echoReq) (echoResp, error) {
		return echoResp{Message: req.Message}, nil
	})

	if op.ReqType != reflect.TypeOf(echoReq{}) {
		t.Fatalf("ReqType = %v, want %v", op.ReqType, reflect.TypeOf(echoReq{}))
	}
	if op.RespType != reflect.TypeOf(echoResp{}) {
		t.Fatalf("RespType = %v, want %v", op.RespType, reflect.TypeOf(echoResp{}))
	}
}

func TestOp_EmptyPayloadUsesZeroValueRequest(t *testing.T) {
	op := module.Op("demo.echo", func(_ context.Context, req echoReq) (echoResp, error) {
		return echoResp{Message: req.Message}, nil
	})

	out, err := op.Invoke(context.Background(), nil)
	if err != nil {
		t.Fatalf("Invoke with empty payload returned error: %v", err)
	}
	if string(out) != `{"message":""}` {
		t.Fatalf("Invoke output = %s, want %s", out, `{"message":""}`)
	}
}
