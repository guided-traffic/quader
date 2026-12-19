package composer

import (
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_AComposerLookupReadsWhatPackagistAndDrupalOfferToCopy: the commands and pages Packagist, Drupal.org and a README show to
// copy read as the package in lower case and the version they name exactly; a constraint names none; a text of no package's name is
// the shape error. Unit, milliseconds.
func TestR_CUR_029_AComposerLookupReadsWhatPackagistAndDrupalOfferToCopy(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"monolog/monolog", "monolog/monolog", ""},
		{"Monolog/Monolog", "monolog/monolog", ""},
		{"composer require monolog/monolog", "monolog/monolog", ""},
		{"composer req monolog/monolog", "monolog/monolog", ""},
		{"composer r monolog/monolog", "monolog/monolog", ""},
		{`composer require "monolog/monolog:^3.0"`, "monolog/monolog", ""},
		{"composer require monolog/monolog:3.8.1", "monolog/monolog", "3.8.1.0"},
		{"composer require monolog/monolog=v3.8.1", "monolog/monolog", "3.8.1.0"},
		{`composer require "monolog/monolog 3.8.1"`, "monolog/monolog", "3.8.1.0"},
		{"composer require --dev -W phpunit/phpunit", "phpunit/phpunit", ""},
		{"composer -d app require --prefer-install dist monolog/monolog", "monolog/monolog", ""},
		{"composer global require friendsofphp/php-cs-fixer", "friendsofphp/php-cs-fixer", ""},
		{"php composer.phar require monolog/monolog", "monolog/monolog", ""},
		{"$ composer create-project laravel/laravel example-app", "laravel/laravel", ""},
		{"composer create-project -s dev drupal/recommended-project:11.1.0 my_site", "drupal/recommended-project", "11.1.0.0"},
		{`composer create-project symfony/skeleton:"7.2.*" my_project`, "symfony/skeleton", ""},
		{"composer show -s monolog/monolog", "monolog/monolog", ""},
		{"composer show monolog/monolog", "monolog/monolog", ""},
		{"monolog/monolog:^3.0", "monolog/monolog", ""},
		{"monolog/monolog:~3.8 || ^4.0", "monolog/monolog", ""},
		{"monolog/monolog:3.8.1", "monolog/monolog", "3.8.1.0"},
		{"monolog/monolog:3.8.1@dev", "monolog/monolog", "3.8.1.0"},
		{"monolog/monolog:dev-main#a1b2c3d", "monolog/monolog", "dev-main"},
		{"https://packagist.org/packages/monolog/monolog", "monolog/monolog", ""},
		{"https://packagist.org/packages/monolog/monolog#3.8.1", "monolog/monolog", "3.8.1.0"},
		{"https://packagist.org/packages/monolog/monolog#dev-main", "monolog/monolog", "dev-main"},
		{"https://packagist.org/packages/monolog/monolog/stats", "monolog/monolog", ""},
		{"drupal/token", "drupal/token", ""},
		{"composer require 'drupal/token:^1.15'", "drupal/token", ""},
		{"https://www.drupal.org/project/token", "drupal/token", ""},
		{"https://drupal.org/project/token/releases/8.x-1.15", "drupal/token", "1.15.0.0"},
		{"https://www.drupal.org/project/pathauto/releases/2.0.0-beta1", "drupal/pathauto", "2.0.0.0-beta1"},
		{"https://www.drupal.org/project/drupal", "drupal/core", ""},
		{"drupal/drupal", "drupal/drupal", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{
		"monolog", "composer require", "composer install", "php", "ext-json", "kit core", "https://packagist.org/search/?q=monolog",
		"https://example.com/packages/monolog/monolog",
	} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a package; want the shape error", in)
		}
	}
}
