package http

import (
	"net/http"
	"time"

	"go.uber.org/zap"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/usecase"
)

type Service struct {
	now     func() time.Time
	logger  *zap.Logger
	usecase usecase.Usecase
}

func NewService(usecase usecase.Usecase, logger *zap.Logger) *Service {
	v := &Service{
		now:     time.Now,
		logger:  logger,
		usecase: usecase,
	}
	return v
}

func (s *Service) Register(mux *http.ServeMux) {
	// pprof (プロファイル) を使うときは、次の行のコメントを外す
	// registerProfiler(mux)
	mux.HandleFunc("GET /{$}", livenessCheck)
	mux.HandleFunc("GET /series", s.listSeries)
	mux.HandleFunc("GET /seasons", s.listSeasons)
	mux.HandleFunc("GET /episodes", s.listEpisodes)
	mux.HandleFunc("GET /viewingHistories", s.listViewingHistories)
}
