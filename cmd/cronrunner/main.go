/*
Copyright 2026 The Tekton Authors

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"fmt"
	"os"

	triggersclientset "github.com/tektoncd/triggers/pkg/client/clientset/versioned"
	"github.com/tektoncd/triggers/pkg/cronrunner"
	stresources "github.com/tektoncd/triggers/pkg/reconciler/scheduledtemplate/resources"
	"go.uber.org/zap"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"knative.dev/pkg/logging"
	"knative.dev/pkg/signals"
)

func main() {
	os.Exit(run())
}

func run() int {
	zapLogger, err := zap.NewProduction()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create logger: %v\n", err)
		return 1
	}
	defer func() { _ = zapLogger.Sync() }()
	logger := zapLogger.Sugar().Named("cronrunner")

	namespace := os.Getenv(stresources.EnvScheduledTemplateNamespace)
	name := os.Getenv(stresources.EnvScheduledTemplateName)
	if namespace == "" || name == "" {
		logger.Errorf("%s and %s environment variables are required",
			stresources.EnvScheduledTemplateNamespace, stresources.EnvScheduledTemplateName)
		return 1
	}
	logger = logger.With("namespace", namespace, "scheduledTemplate", name)

	cfg, err := rest.InClusterConfig()
	if err != nil {
		logger.Errorw("failed to get in-cluster config", zap.Error(err))
		return 1
	}

	kubeClient, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		logger.Errorw("failed to create kubernetes client", zap.Error(err))
		return 1
	}
	triggersClient, err := triggersclientset.NewForConfig(cfg)
	if err != nil {
		logger.Errorw("failed to create triggers client", zap.Error(err))
		return 1
	}
	dynamicClient, err := dynamic.NewForConfig(cfg)
	if err != nil {
		logger.Errorw("failed to create dynamic client", zap.Error(err))
		return 1
	}

	ctx := logging.WithLogger(signals.NewContext(), logger)
	runner := &cronrunner.Runner{
		TriggersClient:  triggersClient,
		DynamicClient:   dynamicClient,
		DiscoveryClient: kubeClient.Discovery(),
		Logger:          logger,
	}

	if err := runner.Run(ctx, namespace, name); err != nil {
		logger.Errorw("cronrunner failed", zap.Error(err))
		return 1
	}
	return 0
}
