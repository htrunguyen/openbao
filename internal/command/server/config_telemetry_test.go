// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRollbackMetricConfigs(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		name                 string
		telemetryConfig      string
		wantMountPoint       bool
		wantJobManagerLabels bool
	}{
		{
			name:            "defaults",
			telemetryConfig: "",
		},
		{
			name: "enabled",
			telemetryConfig: `
  add_mount_point_rollback_metrics = true
  add_job_manager_queue_id_labels  = true
`,
			wantMountPoint:       true,
			wantJobManagerLabels: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			configData := "ui = true\n\ntelemetry {\n  statsd_address = \"foo\"\n" + tc.telemetryConfig + "}\n"
			config, err := ParseConfig(configData, "test")
			require.NoError(t, err)
			require.Equal(t, tc.wantMountPoint, config.Telemetry.RollbackMetricsIncludeMountPoint)
			require.Equal(t, tc.wantJobManagerLabels, config.Telemetry.JobManagerQueueIDLabels)
		})
	}
}

func TestMetricFilterConfigs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		configFile            string
		expectedFilterDefault *bool
		expectedPrefixFilter  []string
	}{
		{
			"./test-fixtures/telemetry/valid_prefix_filter.hcl",
			nil,
			[]string{"-vault.expire", "-vault.audit", "+vault.expire.num_irrevocable_leases"},
		},
		{
			"./test-fixtures/telemetry/filter_default_override.hcl",
			new(false),
			[]string(nil),
		},
	}
	t.Run("validate metric filter configs", func(t *testing.T) {
		t.Parallel()

		for _, tc := range cases {
			config, err := LoadConfigFile(tc.configFile, nil)
			require.NoError(t, err)

			assert.Equal(t, tc.expectedFilterDefault, config.Telemetry.FilterDefault)
			assert.Equal(t, tc.expectedPrefixFilter, config.Telemetry.PrefixFilter)
		}
	})
}
