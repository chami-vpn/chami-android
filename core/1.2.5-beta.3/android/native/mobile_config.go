package libv2ray

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/xtls/xray-core/core/configpb"
	"github.com/xtls/xray-core/infra/conf"
	"github.com/xtls/xray-core/infra/conf/serial"
)

// Android supplies standard JSON. Only inspect the raw tree for these optional
// fields, including escaped keys inside XHTTP extra and nested transport masks.
var mobileOptions = regexp.MustCompile(`(?i)"(debug|sessionIDLength)"|\\u`)

func buildMobileConfig(content string) (*configpb.Config, error) {
	config, err := serial.DecodeJSONConfigStrict(strings.NewReader(content))
	if err != nil {
		return nil, err
	}
	if mobileOptions.MatchString(content) {
		decoder := json.NewDecoder(strings.NewReader(content))
		decoder.UseNumber()
		var tree any
		if err := decoder.Decode(&tree); err != nil {
			return nil, err
		}
		changed, err := checkMobileOptions("", tree)
		if err != nil {
			return nil, err
		}
		if changed {
			raw, err := json.Marshal(tree)
			if err != nil {
				return nil, err
			}
			config = new(conf.Config)
			if err := json.Unmarshal(raw, config); err != nil {
				return nil, err
			}
		}
	}
	// Subscription data must never change the process shared with the live VPN.
	config.Env = nil
	return config.Build()
}

func checkMobileOptions(parent string, node any) (bool, error) {
	changed := false
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			if strings.EqualFold(key, "debug") && child == true &&
				(strings.EqualFold(parent, "quicParams") || strings.EqualFold(parent, "quicConfig")) {
				// Building QUIC debug options sets process-wide environment variables.
				value[key] = false
				changed = true
			}
			if strings.EqualFold(key, "sessionIDLength") &&
				(strings.EqualFold(parent, "xhttpSettings") || strings.EqualFold(parent, "splithttpSettings") || strings.EqualFold(parent, "extra")) {
				// Bound XHTTP identifier generation before the core computes the key space.
				raw, err := json.Marshal(child)
				if err != nil {
					return false, err
				}
				var length conf.Int32Range
				if err := json.Unmarshal(raw, &length); err != nil || length.From < 0 || length.To > 256 {
					return false, fmt.Errorf("XHTTP sessionIDLength is outside the mobile limit (0..256)")
				}
			}
			modified, err := checkMobileOptions(key, child)
			if err != nil {
				return false, err
			}
			changed = changed || modified
		}
	case []any:
		for _, child := range value {
			modified, err := checkMobileOptions(parent, child)
			if err != nil {
				return false, err
			}
			changed = changed || modified
		}
	}
	return changed, nil
}
