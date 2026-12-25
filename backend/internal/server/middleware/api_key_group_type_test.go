package middleware

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyGroupRejectsRetiredType(t *testing.T) {
	id := int64(1)
	key := &service.APIKey{GroupID: &id, Group: &service.Group{ID: id, Status: service.StatusActive}}
	for _, groupType := range []string{"", service.GroupTypeBusiness, "fallback"} {
		key.Group.GroupType = groupType
		_, _, ok := validateAPIKeyGroupAvailable(key)
		require.Equal(t, groupType != "fallback", ok)
	}
}
