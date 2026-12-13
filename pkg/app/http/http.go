package http

import (
	"fmt"
	"net/http"

	"github.com/aws/aws-xray-sdk-go/xray"
	"go.uber.org/zap"
)

type ServerParams struct {
	Port    int
	Logger  *zap.Logger
	Service *Service
}

func NewServer(params *ServerParams) *http.Server {
	const compressLevel = 6
	mux := http.NewServeMux()
	params.Service.Register(mux)

	var handler http.Handler = mux
	handler = xray.Handler(xray.NewFixedSegmentNamer("wsperf-yui0527"), handler)
	handler = newCompressor(compressLevel)(handler)
	handler = newCORS(handler)
	return &http.Server{
		Addr:    fmt.Sprintf(":%d", params.Port),
		Handler: handler,
	}
}
