package service

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"
)

type branchProxyStub struct {
	ProxyRepository
	probed bool
}

func (s *branchProxyStub) Create(context.Context, *Proxy) error { return nil }

func (s *branchProxyStub) ProbeProxy(context.Context, string) (*ProxyExitInfo, int64, error) {
	s.probed = true
	return &ProxyExitInfo{}, 1, nil
}

func TestBranchSiteCreateProxySkipsProbe(t *testing.T) {
	t.Setenv("BRANCH_SITE", "true")
	synctest.Test(t, func(t *testing.T) {
		stub := &branchProxyStub{}
		admin := &adminServiceImpl{proxyRepo: stub, proxyProber: stub}
		_, err := admin.CreateProxy(t.Context(), &CreateProxyInput{Protocol: "http", Host: "localhost", Port: 8080})
		require.NoError(t, err)
		synctest.Wait()
		require.False(t, stub.probed)
	})
}

func TestBranchSiteDisablesExternalCalls(t *testing.T) {
	t.Setenv("BRANCH_SITE", "true")
	ctx := t.Context()
	require.False(t, ExternalQualityGroupEnabled(72))
	svc := &ChannelMonitorV2Service{}
	_, err := svc.ExternalQuality(ctx, 72, "")
	require.ErrorIs(t, err, ErrExternalQualityNotFound)
	_, err = svc.ExternalQualityArtwork(ctx, 72, 1)
	require.ErrorIs(t, err, ErrExternalQualityNotFound)
	_, err = svc.ImportExternalQuality(ctx, ExternalQualityImport{}, 1)
	require.ErrorIs(t, err, ErrExternalQualityNotFound)
	for _, refresh := range []bool{false, true} {
		require.Empty(t, (&VendorStatusService{}).GetSnapshot(ctx, refresh))
	}
	admin := &adminServiceImpl{}
	_, err = admin.CheckProxyQuality(ctx, 1)
	require.ErrorIs(t, err, errProxyProbeDisabled)
	_, err = admin.TestProxy(ctx, 1)
	require.ErrorIs(t, err, errProxyProbeDisabled)
}

func TestBranchSiteSkipsExternalQualityCleanup(t *testing.T) {
	t.Setenv("BRANCH_SITE", "true")
	synctest.Test(t, func(t *testing.T) {
		repo := &externalQualityPrunerStub{called: make(chan struct{}, 1)}
		aggregator := NewChannelMonitorV2Aggregator(repo, nil, nil)
		aggregator.Start()
		defer aggregator.Stop()
		synctest.Wait()
		require.Empty(t, repo.called)
	})
}
