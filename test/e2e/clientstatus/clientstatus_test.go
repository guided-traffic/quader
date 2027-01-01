package clientstatus

import (
	"strings"
	"testing"
)

// TestR_LIM_039_TheStatusIsCountedInTheClientsOwnWords: an output whose other digits happen to be those of the status. Each case holds
// more of the bare digits than refusals; the words count the refusals alone.
func TestR_LIM_039_TheStatusIsCountedInTheClientsOwnWords(t *testing.T) {
	for name, c := range map[string]struct {
		out, digits, words string
		want               int
	}{
		"terraform: a signed address whose expiry ends in 429": {`│ Could not download module "network" (main.tf:1) source code from
│ "https://tf-limits.quader.localhost/api/terraform/e2e/terraform-limits/v1/modules/acme/network/aws/1.0.0/archive.tar.gz?qdr_exp=1798812429&qdr_tid=01a2d18e-c703-741e-878e-95cd2e044192&qdr_sig=…":
│ bad response code: 429.`, "429", GoGetter(429), 1},
		"tofu: the same, fetched twice": {`│ {"https://tf-limits.quader.localhost/archive.tar.gz?qdr_exp=1798812429&qdr_sig=…"}:
│ bad response code: 429.
│ bad response code: 429.`, "429", GoGetter(429), 2},
		"dotnet: a duration": {`  OK https://localhost/api/nuget/e2e/nuget-bytes/v3/flatcontainer/acme.widgets/index.json 429ms
  Response status code does not indicate success: 429 (Too Many Requests).`, "429", NuGet(429), 1},
		"dotnet: the path of the SDK, without a refusal": {`/usr/share/dotnet/sdk/10.0.403/NuGet.targets(196,5): error : Failed to download package 'Acme.Widgets.1.0.0'.
  Response status code does not indicate success: 503 (Service Unavailable).`, "403", NuGet(403), 0},
		"npm: the name of its log, without a refusal": {`npm error code ECONNRESET
npm error A complete log of this run can be found in: /work/home/.npm/_logs/2027-01-01T14_02_09_503Z-debug-0.log`, "503", NPM(503), 0},
		"npm: a name of the run": {`npm error code E403
npm error 403 403 Forbidden - PUT https://localhost/api/npm/e2e/npm-all/shadowed-4403ab - refused`, "403", NPM(403), 1},
		"ansible-galaxy: a temporary path": {`[ERROR]: Failed to download collection tar from 'quader': HTTP Error 503: Service Unavailable
/root/.ansible/tmp/ansible-local-1503x8/tmp`, "503", AnsibleGalaxy(503), 1},
	} {
		t.Run(name, func(t *testing.T) {
			if n := strings.Count(c.out, c.digits); n <= c.want {
				t.Fatalf("the output holds %s %d times, want more than its %d refusals, or the case shows nothing", c.digits, n, c.want)
			}
			if n := strings.Count(c.out, c.words); n != c.want {
				t.Errorf("%q stands %d times in the output, want %d:\n%s", c.words, n, c.want, c.out)
			}
		})
	}
}
