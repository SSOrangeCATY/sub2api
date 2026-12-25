package admin

import (
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/require"
)

func TestGroupRequestsRejectRetiredRouting(t *testing.T) {
	for _, tc := range []struct {
		payload string
		valid   bool
	}{
		{`{"name":"A"}`, true},
		{`{"name":"A","group_type":"business","fallback_group_ids":[],"fallback_rate_multiplier":null}`, true},
		{`{"name":"A","group_type":"fallback"}`, false},
		{`{"name":"A","fallback_group_ids":[2]}`, false},
		{`{"name":"A","fallback_rate_multiplier":0.3}`, false},
	} {
		for _, req := range []any{&CreateGroupRequest{}, &UpdateGroupRequest{}} {
			err := binding.JSON.BindBody([]byte(tc.payload), req)
			if tc.valid {
				require.NoError(t, err, "%T %s", req, tc.payload)
			} else {
				require.Error(t, err, "%T %s", req, tc.payload)
			}
		}
	}
}
