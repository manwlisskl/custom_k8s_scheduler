// controllers/http_api.go
package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	LabelRegion     = "enact.eu/region"      // e.g., "europe"
	LabelZone       = "enact.eu/zone"        // e.g., "eu-central-1a"
	LabelGreenRatio = "enact.eu/green-ratio" // "0..1" as string, e.g. "0.82"
)

// KEEP: validation helper
func parseRatioStrict(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscan(strings.TrimSpace(s), &f)
	if err != nil {
		return 0, err
	}
	if f < 0.0 || f > 1.0 {
		return 0, fmt.Errorf("out of range [0..1]")
	}
	return f, nil
}

// NEW: build the HTTP mux with your handlers.
// This replaces the old startHTTPServer() function.
func (r *RuntimePolicyReconciler) buildHTTPMux() *http.ServeMux {
	logger := log.Log.WithName("httpapi")
	logger.Info("initializing HTTP API handlers")

	mux := http.NewServeMux()

	// Health ping (useful for testing or a Service probe)
	mux.HandleFunc("/ping", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	})

	// PUT/POST /api/v1/nodes/{name}/labels
	mux.HandleFunc("/api/v1/nodes/", func(w http.ResponseWriter, req *http.Request) {
		parts := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
		if len(parts) != 5 || parts[0] != "api" || parts[1] != "v1" || parts[2] != "nodes" || parts[4] != "labels" {
			http.NotFound(w, req)
			return
		}
		if req.Method != http.MethodPut && req.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			fmt.Fprintln(w, "use PUT or POST")
			return
		}
		nodeName := parts[3]

		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, "invalid json: %v\n", err)
			return
		}

		// validate green-ratio if provided
		if v, ok := body[LabelGreenRatio]; ok && strings.TrimSpace(v) != "" {
			if _, err := parseRatioStrict(v); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprintf(w, "invalid %s (must be float 0..1): %v\n", LabelGreenRatio, err)
				return
			}
		}

		ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
		defer cancel()

		n := &corev1.Node{}
		if err := r.Get(ctx, client.ObjectKey{Name: nodeName}, n); err != nil {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprintf(w, "node %q not found: %v\n", nodeName, err)
			return
		}

		orig := n.DeepCopy()
		if n.Labels == nil {
			n.Labels = map[string]string{}
		}
		for k, v := range body {
			if strings.TrimSpace(v) == "" {
				delete(n.Labels, k)
				continue
			}
			n.Labels[k] = v
		}

		if err := r.Patch(ctx, n, client.MergeFrom(orig)); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, "patch failed: %v\n", err)
			return
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"node":   nodeName,
			"labels": body,
			"status": "ok",
		})
	})

	return mux
}

// HTTPAPIRunnable integrates the HTTP API lifecycle with controller-runtime.
type HTTPAPIRunnable struct {
	Server *http.Server
}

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
