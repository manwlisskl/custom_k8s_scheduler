// labels_api.go
package controller

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	corev1 "k8s.io/api/core/v1"
	kerr "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
)

type LabelRequest struct {
	Add    map[string]string `json:"add,omitempty"`
	Remove []string          `json:"remove,omitempty"`
}

var protectedPrefixes = []string{
	"kubernetes.io/",
	"k8s.io/",
	"node.kubernetes.io/",
	"node-role.kubernetes.io/",
	"topology.kubernetes.io/",
	"beta.kubernetes.io/",
}

func isProtectedKey(key string) bool {
	for _, p := range protectedPrefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
		if i := strings.IndexRune(key, '/'); i > 0 {
			prefix := key[:i+1] // include trailing slash
			if strings.HasPrefix(prefix, p) {
				return true
			}
		}
	}
	return false
}

func validateAddSet(add map[string]string, allowProtected bool) error {
	for k, v := range add {
		if errs := validation.IsQualifiedName(k); len(errs) > 0 {
			return fmt.Errorf("invalid label key %q: %v", k, strings.Join(errs, "; "))
		}
		if errs := validation.IsValidLabelValue(v); len(errs) > 0 {
			return fmt.Errorf("invalid label value for %q: %v", k, strings.Join(errs, "; "))
		}
		if !allowProtected && isProtectedKey(k) {
			return fmt.Errorf("label key %q uses a protected prefix; set ALLOW_PROTECTED_LABELS=true to override", k)
		}
	}
	return nil
}

func validateRemoveSet(remove []string, allowProtected bool) error {
	for _, k := range remove {
		if errs := validation.IsQualifiedName(k); len(errs) > 0 {
			return fmt.Errorf("invalid label key in remove %q: %v", k, strings.Join(errs, "; "))
		}
		if !allowProtected && isProtectedKey(k) {
			return fmt.Errorf("label key %q uses a protected prefix; set ALLOW_PROTECTED_LABELS=true to override", k)
		}
	}
	return nil
}

func registerLabelRoutes(r *gin.Engine, client kubernetes.Interface) {
	r.POST("/api/v1/nodes/:name/labels", func(c *gin.Context) {
		nodeName := c.Param("name")
		dryRun := strings.EqualFold(c.Query("dryRun"), "true")
		allowProtected := strings.EqualFold(os.Getenv("ALLOW_PROTECTED_LABELS"), "true")

		var req LabelRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body", "details": err.Error()})
			return
		}
		if err := validateAddSet(req.Add, allowProtected); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := validateRemoveSet(req.Remove, allowProtected); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		var dryRunOpts []string
		if dryRun {
			dryRunOpts = []string{metav1.DryRunAll}
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()

		var updated *corev1.Node
		err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
			node, getErr := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
			if getErr != nil {
				return getErr
			}
			if node.Labels == nil {
				node.Labels = map[string]string{}
			}
			for _, k := range req.Remove {
				delete(node.Labels, k)
			}
			for k, v := range req.Add {
				node.Labels[k] = v
			}
			u, updateErr := client.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{DryRun: dryRunOpts})
			if updateErr != nil {
				return updateErr
			}
			updated = u
			return nil
		})

		if err != nil {
			if kerr.IsNotFound(err) {
				c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("node %q not found", nodeName)})
				return
			}
			c.JSON(http.StatusConflict, gin.H{"error": "failed to update labels", "details": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"node":            updated.Name,
			"dryRun":          dryRun,
			"resourceVersion": updated.ResourceVersion,
			"labels":          updated.Labels,
		})
	})
}

// StartLabelAPIServer boots a minimal Gin server on :8080 in a goroutine.
func StartLabelAPIServer() {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		log.Printf("label API: failed to get in-cluster config: %v", err)
		return
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		log.Printf("label API: failed to create clientset: %v", err)
		return
	}

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	registerLabelRoutes(r, cs)

	addr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}

	go func() {
		if err := r.Run(addr); err != nil {
			log.Fatalf("label API server failed: %v", err)
		}
	}()
}
