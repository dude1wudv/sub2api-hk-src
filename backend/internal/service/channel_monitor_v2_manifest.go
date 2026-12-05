package service

import "context"

type ChannelMonitorV2ModelManifest struct {
	Platforms []ChannelMonitorV2PlatformConfig `json:"platforms"`
	Observed  []ChannelMonitorV2Dimension      `json:"observed"`
}

func (s *ChannelMonitorV2Service) ModelManifest(ctx context.Context, filter ChannelMonitorV2Filter) (*ChannelMonitorV2ModelManifest, error) {
	cfg, err := s.getEnabledConfig(ctx)
	if err != nil {
		return nil, err
	}
	result := &ChannelMonitorV2ModelManifest{
		Platforms: []ChannelMonitorV2PlatformConfig{},
		Observed:  []ChannelMonitorV2Dimension{},
	}
	observationConfig := *cfg
	observationConfig.Platforms = make([]ChannelMonitorV2PlatformConfig, 0, len(cfg.Platforms))
	for _, platform := range cfg.Platforms {
		if platform.Enabled {
			result.Platforms = append(result.Platforms, platform)
			platform.Models = nil
			observationConfig.Platforms = append(observationConfig.Platforms, platform)
		}
	}
	dimensions, err := s.repo.GetDimensions(ctx, filter, observationConfig)
	if err != nil {
		return nil, err
	}
	for _, model := range dimensions.Models {
		if model.RequestCount > 0 {
			result.Observed = append(result.Observed, model)
		}
	}
	return result, nil
}
