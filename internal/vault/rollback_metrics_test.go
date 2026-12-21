// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package vault

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	metrics "github.com/hashicorp/go-metrics/compat"
	"github.com/openbao/openbao/sdk/v2/logical"
	"github.com/openbao/openbao/v2/internal/helper/metricsutil"
	"github.com/openbao/openbao/v2/internal/helper/namespace"
	"github.com/openbao/openbao/v2/internal/helper/testhelpers/corehelpers"
	be "github.com/openbao/openbao/v2/internal/vault/backend"
	"github.com/openbao/openbao/v2/internal/vault/routing"
	"github.com/stretchr/testify/require"
)

func TestRollbackMetricCardinality(t *testing.T) {
	// These tests update the process-wide metrics sink through
	// metrics.NewGlobal, so they must not run in parallel.
	testCases := []struct {
		name              string
		includeMountPoint bool
		queueIDLabels     bool
	}{
		{
			name: "bounded defaults",
		},
		{
			name:              "mount and queue labels opt-in",
			includeMountPoint: true,
			queueIDLabels:     true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			inmem := metrics.NewInmemSink(1000000*time.Hour, 2000000*time.Hour)
			sink := metricsutil.NewClusterMetricSink("test-cluster", inmem)
			sink.TelemetryConsts.RollbackMetricsIncludeMountPoint = tc.includeMountPoint
			sink.TelemetryConsts.JobManagerQueueIDLabels = tc.queueIDLabels

			metricsConf := metrics.DefaultConfig("vault")
			metricsConf.EnableHostname = false
			metricsConf.EnableRuntimeMetrics = false
			_, err := metrics.NewGlobal(metricsConf, inmem)
			require.NoError(t, err)
			t.Cleanup(func() {
				blackholeConf := metrics.DefaultConfig("")
				blackholeConf.EnableRuntimeMetrics = false
				_, _ = metrics.NewGlobal(blackholeConf, &metrics.BlackholeSink{})
			})

			conf := &CoreConfig{
				BuiltinRegistry:    corehelpers.NewMockBuiltinRegistry(),
				NumRollbackWorkers: 4,
				RollbackPeriod:     time.Hour,
				MetricSink:         sink,
				MetricsHelper:      metricsutil.NewMetricsHelper(inmem, false),
			}
			core, _, _ := TestCoreUnsealedWithConfig(t, conf)
			core.logicalBackends["noop"] = func(ctx context.Context, config *logical.BackendConfig) (logical.Backend, error) {
				return &be.Noop{BackendType: logical.TypeLogical}, nil
			}

			ctx := namespace.RootContext(t.Context())
			const numMounts = 25
			for i := range numMounts {
				me := &routing.MountEntry{
					Table: routing.MountTableType,
					Path:  fmt.Sprintf("ephemeral-%d/", i),
					Type:  "noop",
				}
				require.NoError(t, core.mount(ctx, me))
			}

			core.rollback.triggerRollbacks()

			var routeMetricNames map[string]struct{}
			var attemptMetricNames map[string]struct{}
			var queueIDs map[string]struct{}
			queueLabelSeen := false

			require.Eventually(t, func() bool {
				routeMetricNames = map[string]struct{}{}
				attemptMetricNames = map[string]struct{}{}
				queueIDs = map[string]struct{}{}
				queueLabelSeen = false

				for _, intv := range inmem.Data() {
					for name := range intv.Samples {
						if name == "vault.route.rollback" || strings.HasPrefix(name, "vault.route.rollback.") {
							routeMetricNames[name] = struct{}{}
						}
						if name == "vault.rollback.attempt" || strings.HasPrefix(name, "vault.rollback.attempt.") {
							attemptMetricNames[name] = struct{}{}
						}
					}
					for _, gauge := range intv.Gauges {
						if gauge.Name != "rollback.job_manager.queue_length" {
							continue
						}
						for _, label := range gauge.Labels {
							if label.Name == "queue_id" {
								queueLabelSeen = true
								queueIDs[label.Value] = struct{}{}
							}
						}
					}
				}

				if tc.includeMountPoint {
					return len(routeMetricNames) >= numMounts && len(attemptMetricNames) >= numMounts
				}
				return len(routeMetricNames) > 0 && len(attemptMetricNames) > 0 && len(queueIDs) == 0
			}, 5*time.Second, 25*time.Millisecond)

			if tc.includeMountPoint {
				require.Contains(t, routeMetricNames, "vault.route.rollback.ephemeral-0-")
				require.Contains(t, attemptMetricNames, "vault.rollback.attempt.ephemeral-0-")
				require.NotContains(t, routeMetricNames, "vault.route.rollback")
				require.NotContains(t, attemptMetricNames, "vault.rollback.attempt")
			} else {
				require.Equal(t, map[string]struct{}{"vault.route.rollback": {}}, routeMetricNames)
				require.Equal(t, map[string]struct{}{"vault.rollback.attempt": {}}, attemptMetricNames)
			}

			if tc.queueIDLabels {
				require.True(t, queueLabelSeen)
				require.Contains(t, queueIDs, "ephemeral-0/")
			} else {
				require.False(t, queueLabelSeen)
			}
		})
	}
}
