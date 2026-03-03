/*
Copyright (c) 2025 UOWM

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

SPDX-License-Identifier: Apache-2.0

Contributors:

	Athanasios Liatifis - lead developer, quality checks
	Emmanouil Skoularikis - developer, initial Dockerfile setup
	Dimitrios Pliatsios - developer, Dockerfile testing
	Panagiotis Sarigiannidis - academic supervision
*/

package controller

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	kerr "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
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

func registerRuntimePolicyRoutes(r *gin.Engine, cl client.Client) {
	// --- ROUTE 1: Global Search ---
	// Usage: /api/v1/policies?app=my-app
	r.GET("/api/v1/policies", func(c *gin.Context) {
		handlePolicyList(c, cl, "")
	})

	// --- ROUTE 2: Namespace-Scoped Search ---
	// Usage: /api/v1/namespaces/default/policies?app=my-app
	r.GET("/api/v1/namespaces/:namespace/policies", func(c *gin.Context) {
		namespace := c.Param("namespace")
		handlePolicyList(c, cl, namespace)
	})
}

// Helper function to keep code DRY (Don't Repeat Yourself)
func handlePolicyList(c *gin.Context, cl client.Client, namespace string) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var list enacteuv1alpha1.RuntimePolicyList
	var listOpts []client.ListOption

	// 1. Add Namespace filter if provided
	if namespace != "" {
		listOpts = append(listOpts, client.InNamespace(namespace))
	}

	// 2. Dynamically capture ANY query parameter as a label filter
	// c.Request.URL.Query() returns map[string][]string
	queryParams := c.Request.URL.Query()
	if len(queryParams) > 0 {
		selector := client.MatchingLabels{}
		for key, values := range queryParams {
			if len(values) > 0 {
				// Takes the first value provided for that key
				selector[key] = values[0]
			}
		}
		listOpts = append(listOpts, selector)
	}

	// 3. Execution
	if err := cl.List(ctx, &list, listOpts...); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, list.Items)
}

// StartLabelAPIServer boots a minimal Gin server on :8080 in a goroutine.
func StartLabelAPIServer() error {

	log.Printf("[labels_api] StartLabelAPIServer: entered")
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return fmt.Errorf("label API: in-cluster config failed: %w", err)
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return fmt.Errorf("label API: clientset failed: %w", err)
	}

	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(enacteuv1alpha1.AddToScheme(scheme))
	cl, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return fmt.Errorf("label API: controller-runtime client failed: %w", err)
	}

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	registerLabelRoutes(r, cs) // your existing route registrar
	registerRuntimePolicyRoutes(r, cl)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	// Bind first so we *know* it's listening
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("label API: listen %s failed: %w", addr, err)
	}
	log.Printf("label HTTP API listening on %s", addr)
	log.Printf(" - route: /api/v1/nodes/:name/labels [POST]")
	log.Printf(" - route: /api/v1/namespaces/:namespace/runtimepolicies [GET]")

	srv := &http.Server{
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("label API server error: %v", err)
		}
	}()
	return nil

}
