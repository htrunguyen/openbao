// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fairshare

import (
	"testing"
	"time"

	metrics "github.com/hashicorp/go-metrics/compat"
	"github.com/openbao/openbao/v2/internal/helper/metricsutil"
	"github.com/stretchr/testify/require"
)

func TestJobManagerQueueLengthMetricCardinality(t *testing.T) {
	testCases := []struct {
		name          string
		queueIDLabels bool
	}{
		{
			name: "aggregate by default",
		},
		{
			name:          "per-queue labels opt-in",
			queueIDLabels: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			inmem := metrics.NewInmemSink(1000000*time.Hour, 2000000*time.Hour)
			sink := metricsutil.NewClusterMetricSink("test-cluster", inmem)
			sink.TelemetryConsts.JobManagerQueueIDLabels = tc.queueIDLabels

			jm := NewJobManager("test-manager", 1, nil, sink)
			jm.AddJob(SimpleJob(func() {}), "queue-a")
			jm.AddJob(SimpleJob(func() {}), "queue-b")
			jm.AddJob(SimpleJob(func() {}), "queue-c")

			var queueLengthGauges []metrics.GaugeValue
			for _, intv := range inmem.Data() {
				for _, gauge := range intv.Gauges {
					if gauge.Name == "test-manager.job_manager.queue_length" {
						queueLengthGauges = append(queueLengthGauges, gauge)
					}
				}
			}

			if tc.queueIDLabels {
				require.Len(t, queueLengthGauges, 3)
				queueIDs := make(map[string]struct{}, len(queueLengthGauges))
				for _, gauge := range queueLengthGauges {
					var queueID string
					for _, label := range gauge.Labels {
						if label.Name == "queue_id" {
							queueID = label.Value
						}
					}
					queueIDs[queueID] = struct{}{}
					require.Equal(t, float32(1), gauge.Value)
				}
				require.Equal(t, map[string]struct{}{"queue-a": {}, "queue-b": {}, "queue-c": {}}, queueIDs)
				return
			}

			require.Len(t, queueLengthGauges, 1)
			require.Equal(t, float32(3), queueLengthGauges[0].Value)
			for _, label := range queueLengthGauges[0].Labels {
				require.NotEqual(t, "queue_id", label.Name)
			}
		})
	}
}
