package controller

import (
	"context"
	"net/http"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"
)

// Runnable for controller-runtime.
type HTTPAPIRunnable struct {
	Server *http.Server
}

// Be explicit: run only on the leader.
func (h *HTTPAPIRunnable) NeedLeaderElection() bool { return true }

func (h *HTTPAPIRunnable) Start(ctx context.Context) error {
	logger := log.Log.WithName("httpapi")
	logger.Info("starting HTTP API", "addr", h.Server.Addr)

	errCh := make(chan error, 1)
	go func() {
		if err := h.Server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		logger.Info("shutting down HTTP API")
		_ = h.Server.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		return err
	}
}
