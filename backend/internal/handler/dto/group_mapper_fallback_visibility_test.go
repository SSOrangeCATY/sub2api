package dto

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupDTOsOmitRetiredRoutingFields(t *testing.T) {
	group := &service.Group{ID: 7, GroupType: service.GroupTypeBusiness}
	for name, mapped := range map[string]any{
		"admin":   GroupFromServiceAdmin(group),
		"user":    GroupFromService(group),
		"shallow": GroupFromServiceShallow(group),
	} {
		t.Run(name, func(t *testing.T) {
			fields := marshalToMap(t, mapped)
			require.NotContains(t, fields, "fallback_group_ids")
			require.Equal(t, service.GroupTypeBusiness, fields["group_type"])
			require.NotContains(t, fields, "fallback_rate_multiplier")
		})
	}
}
