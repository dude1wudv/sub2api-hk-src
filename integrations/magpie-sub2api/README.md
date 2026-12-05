# Sub2API HK provider for Magpie

This local provider uses the sign-in and model discovery hooks from Randy (broven)'s `magpie-sub2api` 0.2.2, distributed under the MIT license in [LICENSE.upstream](LICENSE.upstream). The HK provider reads `GET /v1/usage` and displays key and subscription windows together. Models use the `sub2api-hk/<model>` prefix.

## Install

Run these commands from the repository root in PowerShell. Replace the example URL with your HK gateway's root address.

```powershell
$pluginPath = (Resolve-Path integrations/magpie-sub2api).Path
npm --prefix $pluginPath install --ignore-scripts
magpie plugin add $pluginPath
$siteOptions = @{ site_url = 'https://api.example.com' } | ConvertTo-Json -Compress
magpie plugin options $pluginPath $siteOptions
magpie plugin login sub2api-hk
magpie quota sub2api-hk --json
```

Enter a name and your HK API key at Magpie's prompts. Magpie stores the account locally. Keep the plugin directory in place so Magpie can reload it. Sign out of `sub2api-hk` before switching the configured gateway to another host. `node --test integrations/magpie-sub2api/usage.test.mjs` exercises the mapping with synthetic responses.

## Ship a single download

Build `standalone.mjs` as a separate Vite library entry. Use `formats: ["es"]` and `fileName: () => "magpie-sub2api-hk.mjs"` in `build.lib`. Define `__HK_MAGPIE_SITE_URL__` as the JSON-encoded public HK gateway root. Vite should bundle the pinned `magpie-sub2api` dependency and keep imports starting with `node:` external. Set `build.target` to `"esnext"` and embed [LICENSE.upstream](LICENSE.upstream) as a `/*! … */` banner in `build.rollupOptions.output`. Set `build.sourcemap` to `false` and publish only the built `.mjs` at the download URL.

The user saves that file to a permanent local path and runs `magpie plugin add <saved-file-path>` followed by `magpie plugin login sub2api-hk`. The file already contains the gateway address. Magpie loads the saved file in place.

## Compatibility

The stock `magpie-sub2api` 0.2.2 plugin can be installed with `magpie plugin add magpie-sub2api@0.2.2` and configured interactively with `magpie plugin login sub2api`. Its `quota_limited` branch returns before reading the subscription. Its subscription branch uses a start-plus-seven-days fallback for a missing weekly reset. The HK provider shows a reset countdown only when the gateway provides a timestamp.
