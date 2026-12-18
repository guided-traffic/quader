// The data providers of tests/Composer/Test/Package/Loader/ValidatingArrayLoaderTest.php at Composer's tag 2.11.4, each config
// written as the JSON of a composer.json.

package entry

// successProvider.
var loaderSuccess = []string{
	`{"name":"foo/bar"}`,
	`{"name":"foo/bar","description":"Foo bar","version":"1.0.0","type":"library","keywords":["a","b_c","D E","éîüø","微信"],"homepage":"https://foo.com","time":"2010-10-10T10:10:10+00:00","license":["MIT","WTFPL"],"authors":[{"name":"Alice","email":"alice@example.org","role":"Lead","homepage":"http://example.org"},{"name":"Bob","homepage":""}],"support":{"email":"mail@example.org","issues":"http://example.org/","forum":"http://example.org/","wiki":"http://example.org/","source":"http://example.org/","irc":"irc://example.org/example","rss":"http://example.org/rss","chat":"http://example.org/chat","security":"https://example.org/security"},"funding":[{"type":"example","url":"https://example.org/fund"},{"url":"https://example.org/fund"}],"require":{"a/b":"1.*","b/c":"~2","example/pkg":">2.0-dev,<2.4-dev","composer-runtime-api":"*"},"require-dev":{"a/b":"1.*","b/c":"*","example/pkg":">2.0-dev,<2.4-dev"},"conflict":{"a/bx":"1.*","b/cx":">2.7","example/pkgx":">2.0-dev,<2.4-dev"},"replace":{"a/b":"1.*","example/pkg":">2.0-dev,<2.4-dev"},"provide":{"a/b":"1.*","example/pkg":">2.0-dev,<2.4-dev"},"suggest":{"foo/bar":"Foo bar is very useful"},"autoload":{"psr-0":{"Foo\\Bar":"src/","":"fallback/libs/"},"classmap":["dir/","dir2/file.php"],"files":["functions.php"]},"include-path":["lib/"],"target-dir":"Foo/Bar","minimum-stability":"dev","repositories":[{"type":"composer","url":"https://repo.packagist.org/"}],"config":{"bin-dir":"bin","vendor-dir":"vendor","process-timeout":10000},"archive":{"exclude":["/foo/bar","baz","!/foo/bar/baz"]},"scripts":{"post-update-cmd":"Foo\\Bar\\Baz::doSomething","post-install-cmd":["Foo\\Bar\\Baz::doSomething"]},"extra":{"random":{"stuff":{"deeply":"nested"}},"branch-alias":{"dev-master":"2.0-dev","dev-old":"1.0.x-dev","3.x-dev":"3.1.x-dev"}},"bin":["bin/foo","bin/bar"],"transport-options":{"ssl":{"local_cert":"/opt/certs/test.pem"}}}`,
	`{"name":"foo/bar","bin":"bin1"}`,
	`{"name":"foo/bar-baz"}`,
	`{"name":"foo/bar--baz"}`,
	`{"name":"foo/b-ar--ba-z"}`,
	`{"name":"npm-asset/angular--core"}`,
	`{"name":"foo/bar","source":{"url":"https://example.org","reference":1234,"type":"baz"},"dist":{"url":"https://example.org","reference":"foobar","type":"baz"}}`,
	`{"name":"foo/bar","type":"php-ext","php-ext":{"extension-name":"ext-xdebug","priority":80,"support-zts":true,"support-nts":false,"build-path":"my-extension-source","download-url-method":"composer-default","os-families":["linux","darwin"],"configure-options":[{"name":"enable-xdebug","needs-value":false,"description":"Enable xdebug support"},{"name":"with-xdebug-path","needs-value":true}]}}`,
	`{"name":"foo/bar","type":"php-ext-zend","php-ext":{"os-families-exclude":["windows"]}}`,
	`{"name":"foo/bar","type":"php-ext","php-ext":{"build-path":null}}`,
	`{"name":"foo/bar","type":"php-ext","php-ext":{"download-url-method":["pre-packaged-binary"]}}`,
	`{"name":"foo/bar","type":"php-ext","php-ext":{"download-url-method":["pre-packaged-binary","pre-packaged-source","composer-default"]}}`,
}

// errorProvider: a config and the errors the loader reports.
var loaderErrors = []struct {
	config string
	errors []string
}{
	{`{"name":"foo"}`, []string{"name : foo is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be words separated by -, . or _. The complete name should match \"^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$\"."}},
	{`{"name":"foo/-bar-"}`, []string{"name : foo/-bar- is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be words separated by -, . or _. The complete name should match \"^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$\"."}},
	{`{"name":"foo/-bar"}`, []string{"name : foo/-bar is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be words separated by -, . or _. The complete name should match \"^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$\"."}},
	{`{"name":"fo--oo/bar"}`, []string{"name : fo--oo/bar is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be words separated by -, . or _. The complete name should match \"^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$\"."}},
	{`{"name":"fo-oo/bar__baz"}`, []string{"name : fo-oo/bar__baz is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be words separated by -, . or _. The complete name should match \"^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$\"."}},
	{`{"name":"fo-oo/bar_.baz"}`, []string{"name : fo-oo/bar_.baz is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be words separated by -, . or _. The complete name should match \"^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$\"."}},
	{`{"name":"foo/bar---baz"}`, []string{"name : foo/bar---baz is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be words separated by -, . or _. The complete name should match \"^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$\"."}},
	{`{"name":"foo/bar","homepage":43}`, []string{"homepage : should be a string, int given"}},
	{`{"name":"foo/bar","support":{"source":[]}}`, []string{"support.source : invalid value, must be a string"}},
	{`{"name":"foo/bar.json"}`, []string{"name : foo/bar.json is invalid, package names can not end in .json, consider renaming it or perhaps using a -json suffix instead."}},
	{`{"name":"com1/foo"}`, []string{"name : com1/foo is reserved, package and vendor names can not match any of: nul, con, prn, aux, com1, com2, com3, com4, com5, com6, com7, com8, com9, lpt1, lpt2, lpt3, lpt4, lpt5, lpt6, lpt7, lpt8, lpt9."}},
	{`{"name":"Foo/Bar"}`, []string{"name : Foo/Bar is invalid, it should not contain uppercase characters. We suggest using foo/bar instead."}},
	{`{"name":"foo/bar","autoload":"strings"}`, []string{"autoload : should be an array, string given"}},
	{`{"name":"foo/bar","autoload":{"psr0":{"foo":"src"}}}`, []string{"autoload : invalid value (psr0), must be one of psr-0, psr-4, classmap, files, exclude-from-classmap"}},
	{`{"name":"foo/bar","transport-options":"test"}`, []string{"transport-options : should be an array, string given"}},
	{`{"name":"foo/bar","source":{"url":"--foo","reference":" --bar","type":"baz"},"dist":{"url":" --foox","reference":"--barx","type":"baz"}}`, []string{"dist.reference : must not start with a \"-\", \"--barx\" given", "dist.url : must not start with a \"-\", \" --foox\" given", "source.reference : must not start with a \"-\", \" --bar\" given", "source.url : must not start with a \"-\", \"--foo\" given"}},
	{`{"name":"foo/bar","require":{"foo/Bar":"1.*"}}`, []string{"require.foo/Bar : a package cannot set a require on itself"}},
	{`{"name":"foo/bar","bin":["bin/foo","../../../../etc/evil","nested/../../escape"]}`, []string{"bin.1 : invalid value (../../../../etc/evil), must not contain a \"..\" path component", "bin.2 : invalid value (nested/../../escape), must not contain a \"..\" path component"}},
	{`{"name":"foo/bar","bin":"../escape"}`, []string{"bin : invalid value (../escape), must not contain a \"..\" path component"}},
	{`{"name":"foo/bar","bin":["bin/foo","bin/32 bit/foo.exe","src\\foo","bin/it's","a*/ namespace Injected; /* x/bin","bin/\u0001foo"]}`, []string{"bin.4 : invalid value (a*/ namespace Injected; /* x/bin), must not contain any of the characters *$`\"&^|<>()%!; nor control characters", "bin.5 : invalid value (bin/\u0001foo), must not contain any of the characters *$`\"&^|<>()%!; nor control characters"}},
	{`{"name":"foo/bar","source":{"url":1},"dist":{"url":null}}`, []string{"source.type : must be present", "source.url : should be a string, int given", "source.reference : must be present", "dist.type : must be present", "dist.url : must be present"}},
	{`{"name":"foo/bar","replace":["acme/bar"]}`, []string{"replace.0 : invalid version constraint (Could not parse version constraint acme/bar: Invalid version string \"acme/bar\")"}},
	{`{"require":{"acme/bar":"^1.0"}}`, []string{"name : must be present"}},
	{`{"name":"foo/bar","type":"library","php-ext":{"extension-name":"ext-foobar"}}`, []string{"php-ext can only be set by packages of type \"php-ext\" or \"php-ext-zend\" which must be C extensions"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"extension-name":123}}`, []string{"php-ext.extension-name : should be a string, int given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"priority":"invalid"}}`, []string{"php-ext.priority : should be an integer, string given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"support-zts":"yes"}}`, []string{"php-ext.support-zts : should be a boolean, string given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"support-nts":1}}`, []string{"php-ext.support-nts : should be a boolean, int given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"build-path":123}}`, []string{"php-ext.build-path : should be a string or null, int given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"download-url-method":123}}`, []string{"php-ext.download-url-method : should be an array or a string, int given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"download-url-method":"invalid-method"}}`, []string{"php-ext.download-url-method.0 : invalid value (invalid-method), must be one of composer-default, pre-packaged-source, pre-packaged-binary"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"download-url-method":[]}}`, []string{"php-ext.download-url-method : must contain at least one element"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"download-url-method":[1,true,[]]}}`, []string{"php-ext.download-url-method.0 : should be a string, int given", "php-ext.download-url-method.1 : should be a string, bool given", "php-ext.download-url-method.2 : should be a string, array given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"download-url-method":["invalid-method","composer-default"]}}`, []string{"php-ext.download-url-method.0 : invalid value (invalid-method), must be one of composer-default, pre-packaged-source, pre-packaged-binary"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"download-url-method":["invalid-method","another-invalid-method"]}}`, []string{"php-ext.download-url-method.0 : invalid value (invalid-method), must be one of composer-default, pre-packaged-source, pre-packaged-binary", "php-ext.download-url-method.1 : invalid value (another-invalid-method), must be one of composer-default, pre-packaged-source, pre-packaged-binary"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"os-families":["linux"],"os-families-exclude":["windows"]}}`, []string{"php-ext : os-families and os-families-exclude cannot both be specified"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"os-families":"linux"}}`, []string{"php-ext.os-families : should be an array, string given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"os-families":[]}}`, []string{"php-ext.os-families : must contain at least one element"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"os-families":["invalid-os","linux"]}}`, []string{"php-ext.os-families.0 : invalid value (invalid-os), must be one of windows, bsd, darwin, solaris, linux, unknown"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"os-families":[123]}}`, []string{"php-ext.os-families.0 : should be a string, int given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"os-families-exclude":"windows"}}`, []string{"php-ext.os-families-exclude : should be an array, string given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"os-families-exclude":[]}}`, []string{"php-ext.os-families-exclude : must contain at least one element"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"os-families-exclude":["invalid"]}}`, []string{"php-ext.os-families-exclude.0 : invalid value (invalid), must be one of windows, bsd, darwin, solaris, linux, unknown"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"configure-options":"invalid"}}`, []string{"php-ext.configure-options : should be an array, string given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"configure-options":["invalid"]}}`, []string{"php-ext.configure-options.0 : should be an array, string given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"configure-options":[{"description":"test"}]}}`, []string{"php-ext.configure-options.0.name : must be present"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"configure-options":[{"name":123}]}}`, []string{"php-ext.configure-options.0.name : should be a string, int given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"configure-options":[{"name":"valid-name","needs-value":"yes"}]}}`, []string{"php-ext.configure-options.0.needs-value : should be a boolean, string given"}},
	{`{"name":"foo/bar","type":"php-ext","php-ext":{"configure-options":[{"name":"valid-name","description":123}]}}`, []string{"php-ext.configure-options.0.description : should be a string, int given"}},
	{`{"name":"foo/bar","source":{"type":"perforce","url":"rsh:touch /tmp/pwned","reference":"//depot/main"}}`, []string{"source.url : invalid Perforce port (\"rsh:touch /tmp/pwned\"), it must be of the form [tcp|ssl:][host:]port"}},
}

// warningProvider: a config, and where the test checks it (its third value), the config the loader passes on with the name a/b.
var loaderWarnings = []struct {
	config, passed string
}{
	{`{"name":"a/b","homepage":"foo:bar"}`, `{"name":"a/b"}`},
	{`{"name":"a/b","support":{"source":"foo:bar","forum":"foo:bar","issues":"foo:bar","wiki":"foo:bar","chat":"foo:bar","security":"foo:bar"}}`, `{"name":"a/b"}`},
	{`{"name":"foo/bar","require":{"foo/baz":"*","bar/baz":">=1.0","bar/hacked":"@stable","bar/woo":"1.0.0"}}`, ``},
	{`{"name":"foo/bar","require":{"foo/baz":">1, <0.5","bar/baz":"dev-main, >0.5"}}`, ``},
	{`{"name":"foo/bar","require":{"bar/unstable":"0.3.0"}}`, ``},
	{`{"name":"foo/bar","extra":{"branch-alias":{"5.x-dev":"3.1.x-dev"}}}`, ``},
	{`{"name":"foo/bar","extra":{"branch-alias":{"5.x-dev":"3.1-dev"}}}`, ``},
	{`{"name":"foo/bar","require":{"Foo/Baz":"^1.0"}}`, ``},
	{`{"name":"a/b","license":"XXXXX"}`, `{"name":"a/b","license":["XXXXX"]}`},
	{`{"name":"a/b","license":[{"author":"bar"},"MIT"]}`, `{"name":"a/b","license":["MIT"]}`},
}
