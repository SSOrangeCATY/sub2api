//go:build unit

package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

type independentProbeKeyRepo struct {
	APIKeyRepository
	key  *APIKey
	keys map[string]*APIKey
}

func (r *independentProbeKeyRepo) GetByKey(_ context.Context, plain string) (*APIKey, error) {
	if r.keys != nil {
		if key := r.keys[plain]; key != nil {
			return key, nil
		}
		return nil, ErrAPIKeyNotFound
	}
	if r.key == nil {
		return nil, ErrAPIKeyNotFound
	}
	return r.key, nil
}
func TestMonitorGroupIndependentProbeValidatesHeaderCredentials(t *testing.T) {
	repo := &independentProbeKeyRepo{keys: map[string]*APIKey{
		"business": {Group: &Group{Name: "A", GroupType: GroupTypeBusiness}},
		"fallback": {Group: &Group{Name: "entry", GroupType: "fallback"}},
		"other":    {Group: &Group{Name: "B", GroupType: GroupTypeBusiness}},
	}}
	svc := &ChannelMonitorService{localKeys: repo}
	for _, name := range []string{"Authorization", "authorization", "x-api-key", "X-Goog-Api-Key"} {
		for _, credential := range []string{"fallback", "other"} {
			value := credential
			if strings.EqualFold(name, "Authorization") {
				value = "Bearer " + credential
			}
			require.Error(t, svc.validateIndependentProbe(context.Background(), "business", "A", map[string]string{name: value}))
		}
	}
	require.NoError(t, svc.validateIndependentProbe(context.Background(), "business", "A", map[string]string{"Authorization": "Bearer business"}))
	require.NoError(t, svc.validateIndependentProbe(context.Background(), "external", "A", map[string]string{"x-api-key": "external"}))
}
func TestMonitorGroupIndependentProbeRejectsEntryAndMismatchedGroup(t *testing.T) {
	repo := &independentProbeKeyRepo{key: &APIKey{Group: &Group{Name: "A", GroupType: "fallback"}}}
	svc := &ChannelMonitorService{localKeys: repo}
	require.Error(t, svc.validateIndependentProbe(context.Background(), "test-placeholder", "A"))
	repo.key.Group.GroupType = GroupTypeBusiness
	require.NoError(t, svc.validateIndependentProbe(context.Background(), "test-placeholder", "A"))
	require.Error(t, svc.validateIndependentProbe(context.Background(), "test-placeholder", "B"))
	repo.key = nil
	require.NoError(t, svc.validateIndependentProbe(context.Background(), "external-placeholder", "A"))
}
