package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChannelTierPreservesModelMultipliers(t *testing.T) {
	fast, flex, explicit := 2.5, 0.5, 1.25
	p := &ModelPricing{FastMultiplier: &fast, FlexMultiplier: &flex}
	applyChannelServiceTierOverrides(p, &ChannelModelPricing{Platform: PlatformOpenAI})
	require.Equal(t, &fast, p.FastMultiplier)
	require.Equal(t, &flex, p.FlexMultiplier)
	applyChannelServiceTierOverrides(p, &ChannelModelPricing{Platform: PlatformOpenAI, FlexMultiplier: &explicit})
	require.Equal(t, &fast, p.FastMultiplier)
	require.Equal(t, &explicit, p.FlexMultiplier)
}
