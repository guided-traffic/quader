package entry

import "strings"

var (
	downloadURLMethods = [...]string{"composer-default", "pre-packaged-source", "pre-packaged-binary"}
	osFamilies         = [...]string{"windows", "bsd", "darwin", "solaris", "linux", "unknown"}
)

// phpExt is the loader's check of php-ext, which only a package of type php-ext or php-ext-zend may set (a C extension that PIE
// installs): each of its members of the type the loader names, its lists of the values it allows and not empty.
func (c *checker) phpExt() {
	if !c.cfg.isset("php-ext") || !c.validateArray("php-ext") {
		return
	}
	if t := c.cfg.get("type"); !t.isString() || t.text != "php-ext" && t.text != "php-ext-zend" {
		c.errorf(`php-ext can only be set by packages of type "php-ext" or "php-ext-zend" which must be C extensions`)
		c.cfg.unset("php-ext")
		return
	}
	ext := c.cfg.get("php-ext").arr
	c.typed(ext, "extension-name", "a string", kString)
	c.typed(ext, "priority", "an integer", kInt)
	c.typed(ext, "support-zts", "a boolean", kBool)
	c.typed(ext, "support-nts", "a boolean", kBool)
	if b := ext.get("build-path"); b != nil && b.kind != kNull && b.kind != kString {
		c.errorf("php-ext.build-path : should be a string or null, %s given", b.typeName())
		ext.unset("build-path")
	}
	c.downloadURLMethod(ext)
	if ext.isset("os-families") && ext.isset("os-families-exclude") {
		c.errorf("php-ext : os-families and os-families-exclude cannot both be specified")
		ext.unset("os-families")
		ext.unset("os-families-exclude")
	} else {
		c.osFamilies(ext, "os-families")
		c.osFamilies(ext, "os-families-exclude")
	}
	c.configureOptions(ext)
	if ext.len() == 0 {
		c.cfg.unset("php-ext")
	}
}

func (c *checker) typed(a *array, key, want string, k kind) {
	if v := a.get(key); v != nil && v.kind != kNull && v.kind != k {
		c.errorf("php-ext.%s : should be %s, %s given", key, want, v.typeName())
		a.unset(key)
	}
}

func (c *checker) downloadURLMethod(ext *array) {
	v := ext.get("download-url-method")
	if v == nil || v.kind == kNull {
		return
	}
	if v.kind != kArray && v.kind != kString {
		c.errorf("php-ext.download-url-method : should be an array or a string, %s given", v.typeName())
		ext.unset("download-url-method")
		return
	}
	methods := newArray(false)
	if v.kind == kArray {
		methods = v.arr
	} else {
		methods.add("0", v)
	}
	if methods.len() == 0 {
		c.errorf("php-ext.download-url-method : must contain at least one element")
		ext.unset("download-url-method")
		return
	}
	for _, k := range methods.each() {
		switch m := methods.get(k); {
		case m.kind != kString:
			c.errorf("php-ext.download-url-method.%s : should be a string, %s given", k, m.typeName())
			ext.unset("download-url-method")
		case !contains(downloadURLMethods[:], m.text):
			c.errorf("php-ext.download-url-method.%s : invalid value (%s), must be one of %s", k, m.text, strings.Join(downloadURLMethods[:], ", "))
			ext.unset("download-url-method")
		}
	}
}

func (c *checker) osFamilies(ext *array, field string) {
	v := ext.get(field)
	if v == nil || v.kind == kNull {
		return
	}
	switch {
	case v.kind != kArray:
		c.errorf("php-ext.%s : should be an array, %s given", field, v.typeName())
		ext.unset(field)
		return
	case v.arr.len() == 0:
		c.errorf("php-ext.%s : must contain at least one element", field)
		ext.unset(field)
		return
	}
	for _, k := range v.arr.each() {
		switch f := v.arr.get(k); {
		case f.kind != kString:
			c.errorf("php-ext.%s.%s : should be a string, %s given", field, k, f.typeName())
			v.arr.unset(k)
		case !contains(osFamilies[:], f.text):
			c.errorf("php-ext.%s.%s : invalid value (%s), must be one of %s", field, k, f.text, strings.Join(osFamilies[:], ", "))
			v.arr.unset(k)
		}
	}
	if v.arr.len() == 0 {
		ext.unset(field)
	}
}

func (c *checker) configureOptions(ext *array) {
	v := ext.get("configure-options")
	if v == nil || v.kind == kNull {
		return
	}
	if v.kind != kArray {
		c.errorf("php-ext.configure-options : should be an array, %s given", v.typeName())
		ext.unset("configure-options")
		return
	}
	for _, k := range v.arr.each() {
		opt := v.arr.get(k)
		path := "php-ext.configure-options." + k
		switch {
		case !opt.isArray():
			c.errorf("%s : should be an array, %s given", path, opt.typeName())
			v.arr.unset(k)
			continue
		case !opt.arr.isset("name"):
			c.errorf("%s.name : must be present", path)
			v.arr.unset(k)
			continue
		case opt.arr.get("name").kind != kString:
			c.errorf("%s.name : should be a string, %s given", path, opt.arr.get("name").typeName())
			v.arr.unset(k)
			continue
		}
		if n := opt.arr.get("needs-value"); n != nil && n.kind != kNull && n.kind != kBool {
			c.errorf("%s.needs-value : should be a boolean, %s given", path, n.typeName())
			opt.arr.unset("needs-value")
		}
		if d := opt.arr.get("description"); d != nil && d.kind != kNull && d.kind != kString {
			c.errorf("%s.description : should be a string, %s given", path, d.typeName())
			opt.arr.unset("description")
		}
	}
	if v.arr.len() == 0 {
		ext.unset("configure-options")
	}
}
