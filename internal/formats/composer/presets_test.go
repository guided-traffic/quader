package composer

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_COMPOSER_018_PackagistAsksForAContact: of the two presets Packagist's asks for a contact address, by its host, and Drupal's does
// not. Unit tier, no data.
func TestR_COMPOSER_018_PackagistAsksForAContact(t *testing.T) {
	f := catalog.Facts{UpstreamPresets: upstreamPresets()}
	for url, want := range map[string]bool{
		"https://repo.packagist.org/": true, "https://repo.packagist.org/mirror/": true, "http://repo.packagist.org/": false,
		"https://packages.drupal.org/8/": false, "https://packagist.example.com/": false,
	} {
		if got := f.PresetAsksContact(url); got != want {
			t.Errorf("%s asks for a contact: %v, want %v", url, got, want)
		}
	}
}
