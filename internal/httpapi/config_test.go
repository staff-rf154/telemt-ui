package httpapi

import (
	"testing"

	"github.com/staff-rf154/telemt-ui/internal/telemtconfig"
)

func TestExpandedMapKeysHidesFullyExpandedContainers(t *testing.T) {
	hidden := expandedMapKeys(telemtconfig.StoreParams())

	for _, key := range []string{
		"censorship",
		"censorship.tls_fetch",
		"general",
		"timeouts",
	} {
		if !hidden[key] {
			t.Errorf("expandedMapKeys() should hide %q", key)
		}
	}

	for _, key := range []string{
		"censorship.exclusive_mask",
		"access.users",
		"dc_overrides",
	} {
		if hidden[key] {
			t.Errorf("expandedMapKeys() should keep dynamic map %q", key)
		}
	}
}
