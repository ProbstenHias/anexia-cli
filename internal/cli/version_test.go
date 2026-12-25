package cli

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveVersion(t *testing.T) {
	module := func(version string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: version}}
	}

	tests := []struct {
		name   string
		linked string
		info   *debug.BuildInfo
		want   string
	}{
		{name: "release ldflags win", linked: "1.2.3", info: module("v9.9.9"), want: "1.2.3"},
		{name: "go install uses the module version", linked: "dev", info: module("v1.2.3"), want: "v1.2.3"},
		{name: "unversioned module", linked: "dev", info: module("(devel)"), want: "dev"},
		{name: "empty module version", linked: "dev", info: module(""), want: "dev"},
		{name: "no build info", linked: "dev", info: nil, want: "dev"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, resolveVersion(tt.linked, tt.info))
		})
	}
}
