//go:build !js

package rtc

import "github.com/pion/webrtc/v4"

// VNetHook configures a SettingEngine against a virtual network
// (pion/transport's vnet) for NAT-traversal tests. Lives in a
// native-tagged file so Config's own field can name the type without
// pulling webrtc into config.go's import set — and so the js build,
// which has no SettingEngine at all, never sees it.
type VNetHook func(se *webrtc.SettingEngine) error
