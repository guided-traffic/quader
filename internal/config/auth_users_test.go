package config

import "testing"

func TestR_AUTH_021_TheDormancySettings(t *testing.T) {
	t.Run("R-AUTH-021 the defaults are 90 days and a warning 14 days before", func(t *testing.T) {
		c, err := loadWith(t)
		if err != nil || c.Config.Auth.Users.DormancyPeriod.Hours() != 2160 || c.Config.Auth.Users.DormancyWarning.Hours() != 336 {
			t.Fatalf("%+v %v", c.Config.Auth.Users, err)
		}
	})
	t.Run("R-AUTH-021 a warning not shorter than the period is refused, and 0 switches the dormancy off", func(t *testing.T) {
		if _, err := loadWith(t, "QUADER_AUTH_USERS_DORMANCY_WARNING=2160h"); !hasIssue(err, "auth.users.dormancy_warning") {
			t.Fatalf("got %v", err)
		}
		if _, err := loadWith(t, "QUADER_AUTH_USERS_DORMANCY_PERIOD=0s"); err != nil {
			t.Fatalf("0 switches it off: %v", err)
		}
	})
}
