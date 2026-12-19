package rubygems

import (
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_ARubyGemsLookupReadsACopiedCommandOrPage: a gem's name as written, gem install and bundle add with their version flags, a
// page of rubygems.org with its version; a text of no gem name is the shape error.
func TestR_CUR_029_ARubyGemsLookupReadsACopiedCommandOrPage(t *testing.T) {
	base, _ := url.Parse("https://rubygems.org/")
	cases := map[string]discover.Typed{
		"rails":                      {Name: "rails"},
		"Acme_Tools":                 {Name: "Acme_Tools"},
		"gem install rails -v 8.1.1": {Name: "rails", Version: "8.1.1"},
		"$ gem install nokogiri --platform x86_64-linux":                      {Name: "nokogiri"},
		"bundle add sidekiq --version '~> 7.0'":                               {Name: "sidekiq"},
		"https://rubygems.org/gems/rails":                                     {Name: "rails"},
		"https://rubygems.org/gems/rails/versions/8.0.4":                      {Name: "rails", Version: "8.0.4"},
		"https://rubygems.org/gems/nokogiri/versions/1.18.9-x86_64-linux-gnu": {Name: "nokogiri", Version: "1.18.9"},
	}
	for text, want := range cases {
		got, err := (remoteAdapter{}).ReadLookup(base, text)
		if err != nil || got != want {
			t.Errorf("%q: %+v %v, want %+v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "gem install", "-rails", "rails 8.1"} {
		if _, err := (remoteAdapter{}).ReadLookup(base, text); err == nil {
			t.Errorf("%q is read as a gem", text)
		}
	}
}
