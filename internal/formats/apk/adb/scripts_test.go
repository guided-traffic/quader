package adb

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
)

// TestR_APK_11560_AScriptWithoutANameLeavesThemUnread: a v3 package whose scripts object holds a script in a field Quader has no name for has
// its scripts unread, since a page that names the others would read as if they were all; an empty field says nothing. Unit, microseconds.
func TestR_APK_11560_AScriptWithoutANameLeavesThemUnread(t *testing.T) {
	for further, read := range map[string]bool{"": true, "true\n": false} {
		e := newEncoder(256)
		fields := make([]uint32, len(scriptNames)+1)
		fields[1] = e.blob("true\n")
		if further != "" {
			fields[len(scriptNames)] = e.blob(further)
		}
		object := e.object(fields)
		d, err := newDoc(e.finish(object), apkfile.NewBudget(1<<20, nil))
		if err != nil {
			t.Fatal(err)
		}
		set, err := d.scripts(object)
		if err != nil {
			t.Fatal(err)
		}
		if list, ok := set.Scripts(nil); ok != read || read && len(list) != 1 {
			t.Errorf("with %q in the eighth field: %+v, read %t; want read %t", further, list, ok, read)
		}
	}
}
