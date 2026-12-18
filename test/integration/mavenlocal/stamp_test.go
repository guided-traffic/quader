//go:build integration

package mavenlocal

import (
	"bytes"
	"crypto/md5" //nolint:gosec // sbt's checksum files are SHA-1 and MD5; nothing here relies on them for security
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
)

// sbtDir is the version folder sbt 1 publishes `org.acme:lib_3:0.2.0-SNAPSHOT` to, by the base-version names of its files.
const sbtDir = "org/acme/lib_3/0.2.0-SNAPSHOT/"

// sbtPOM is the POM sbt 1.13.2 wrote for lib_3 0.2.0-SNAPSHOT in the run of formats/maven.md's client table, its <repositories> left
// out: under 1 KiB.
func sbtPOM() []byte {
	return []byte(`<?xml version='1.0' encoding='UTF-8'?>
<project xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 http://maven.apache.org/xsd/maven-4.0.0.xsd" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns="http://maven.apache.org/POM/4.0.0">
    <modelVersion>4.0.0</modelVersion>
    <groupId>org.acme</groupId>
    <artifactId>lib_3</artifactId>
    <packaging>jar</packaging>
    <description>lib</description>
    <version>0.2.0-SNAPSHOT</version>
    <name>lib</name>
    <organization>
        <name>org.acme</name>
    </organization>
    <dependencies>
        <dependency>
            <groupId>org.scala-lang</groupId>
            <artifactId>scala3-library_3</artifactId>
            <version>3.3.9</version>
        </dependency>
    </dependencies>
</project>`)
}

// md5Hex is the text of a file's .md5 as sbt writes it.
func md5Hex(b []byte) []byte {
	s := md5.Sum(b) //nolint:gosec // see the import
	return []byte(hex.EncodeToString(s[:]))
}

// sbtKinds are the files of sbt 1's publish in the order it sends them, by the suffix after `lib_3-0.2.0-SNAPSHOT`.
var sbtKinds = []string{".pom", ".jar", "-sources.jar", "-javadoc.jar"}

// sbtFiles are the bodies of one publish, by kind: the POM and three JARs of bytes that name seed.
func sbtFiles(seed string) map[string][]byte {
	return map[string][]byte{
		".pom": sbtPOM(), ".jar": []byte("PK\x03\x04 the classes of lib_3 " + seed),
		"-sources.jar": []byte("PK\x03\x04 the sources of lib_3 " + seed), "-javadoc.jar": []byte("PK\x03\x04 the javadoc of lib_3 " + seed),
	}
}

// replaySbt sends sbt 1.13.2's publish as it was logged (formats/maven.md, the client table): the POM first without credentials, which
// meets the 401, then again with them, its .sha1 and .md5, then the JAR, the sources and the javadoc, each followed by its .sha1 and .md5,
// every name the base version's.
func replaySbt(t *testing.T, e *env, seed string) {
	t.Helper()
	fs := sbtFiles(seed)
	a := e.put("", sbtDir+"lib_3-0.2.0-SNAPSHOT.pom", fs[".pom"])
	status(t, a, http.StatusUnauthorized, "")
	if got := a.Header.Get("WWW-Authenticate"); !strings.HasPrefix(got, "Basic ") {
		t.Fatalf("the challenge of sbt's first PUT is %q", got)
	}
	for _, k := range sbtKinds {
		p := sbtDir + "lib_3-0.2.0-SNAPSHOT" + k
		status(t, e.put(e.tokA, p, fs[k]), http.StatusCreated, "")
		status(t, e.put(e.tokA, p+".sha1", sha1Hex(fs[k])), http.StatusCreated, "")
		status(t, e.put(e.tokA, p+".md5", md5Hex(fs[k])), http.StatusCreated, "")
	}
}

// build is a row of maven_builds of lib_3 0.2.0-SNAPSHOT with the name of its uploader and the kinds of its live files.
type build struct {
	number   int
	stamped  bool
	uploader string
	kinds    []string
}

// builds are the rows of maven_builds of lib_3 0.2.0-SNAPSHOT in the repository, by number.
func (e *env) builds(t *testing.T) []build {
	t.Helper()
	var out []build
	e.st.Query(`SELECT b.number, b.stamped, COALESCE(p.name, ''),
	        COALESCE(array_agg(f.classifier || '.' || f.extension ORDER BY f.classifier, f.extension) FILTER (WHERE f.path IS NOT NULL), '{}')
	    FROM maven_builds b JOIN repositories r ON r.id = b.repo_id
	    LEFT JOIN principal p ON p.id::text = b.uploader
	    LEFT JOIN maven_files f ON f.repo_id = b.repo_id AND f.group_id = b.group_id AND f.artifact_id = b.artifact_id
	         AND f.version = b.version AND f.build_number = b.number AND f.build_time = b.built_at AND f.removed_at IS NULL
	    WHERE r.key = $1 AND b.artifact_id = 'lib_3' AND b.version = '0.2.0-SNAPSHOT'
	    GROUP BY b.number, b.built_at, b.stamped, p.name ORDER BY b.number`,
		func(rows pgx.Rows) error {
			var b build
			if err := rows.Scan(&b.number, &b.stamped, &b.uploader, &b.kinds); err != nil {
				return err
			}
			out = append(out, b)
			return nil
		}, repo)
	return out
}

// sbtPublishesAreStamped: sbt 1.13.2's publish replayed twice is two builds Quader stamped, which the snapshot document and a
// base-version read answer; a build Maven deploys after them is build 3; bob's file opens a build of its own and his checksum of a file he
// did not send is 409; a publish's four kinds sent at once share one build, and four JARs of one name sent at once are four builds, none
// lost (R-MVN-028, Q-MVN-54 to Q-MVN-56). About 50 requests of files below 1.1 KiB.
func sbtPublishesAreStamped(t *testing.T, e *env) {
	t.Run("sbt 1's publish replayed twice is builds 1 and 2", func(t *testing.T) {
		e := e.at(t)
		replaySbt(t, e, "first")
		replaySbt(t, e, "second")
		all := []string{".jar", ".pom", "javadoc.jar", "sources.jar"}
		got := e.builds(t)
		if len(got) != 2 || got[1].number != 2 || !got[0].stamped || !got[1].stamped || got[1].uploader != "alice" ||
			fmt.Sprint(got[0].kinds) != fmt.Sprint(all) || fmt.Sprint(got[1].kinds) != fmt.Sprint(all) {
			t.Fatalf("the builds are %+v, want builds 1 and 2 stamped by alice, each with the POM and three JARs", got)
		}
		d := e.read(t, sbtDir+"maven-metadata.xml")
		if d.Versioning.Snapshot.BuildNumber != 2 || !strings.HasSuffix(d.snapshotValues()[".jar"], "-2") {
			t.Fatalf("the snapshot document names %+v", d.Versioning)
		}
		second := sbtFiles("second")
		for _, k := range []string{".pom", ".jar"} {
			if a := e.get(e.tokC, sbtDir+"lib_3-0.2.0-SNAPSHOT"+k); a.Status != http.StatusOK || !bytes.Equal(a.Body, second[k]) {
				t.Fatalf("the base-version %s reads %d %q, want build 2's", k, a.Status, a.Body)
			}
		}
	})

	t.Run("a build Maven deploys after them is build 3", func(t *testing.T) {
		e := e.at(t)
		const stamped = sbtDir + "lib_3-0.2.0-20261218.120000-3"
		status(t, e.put(e.tokA, stamped+".jar", []byte("PK\x03\x04 build 3 by Maven")), http.StatusCreated, "")
		status(t, e.put(e.tokA, stamped+".pom", sbtPOM()), http.StatusCreated, "")
		if got := e.builds(t); len(got) != 3 || got[2].number != 3 || got[2].stamped {
			t.Fatalf("the builds are %+v, want build 3 as Maven stamped it", got)
		}
		if d := e.read(t, sbtDir+"maven-metadata.xml"); d.Versioning.Snapshot.BuildNumber != 3 {
			t.Fatalf("the snapshot document names build %d, want 3", d.Versioning.Snapshot.BuildNumber)
		}
	})

	t.Run("bob's file opens a build of its own, his checksum of a file he did not send is 409", func(t *testing.T) {
		e := e.at(t)
		jar := []byte("PK\x03\x04 the classes of lib_3 by bob")
		status(t, e.put(e.tokB, sbtDir+"lib_3-0.2.0-SNAPSHOT.jar", jar), http.StatusCreated, "")
		status(t, e.put(e.tokB, sbtDir+"lib_3-0.2.0-SNAPSHOT.jar.sha1", sha1Hex(jar)), http.StatusCreated, "")
		status(t, e.put(e.tokB, sbtDir+"lib_3-0.2.0-SNAPSHOT.pom.sha1", sha1Hex(sbtPOM())), http.StatusConflict, "snapshot_checksum_without_file")
		got := e.builds(t)
		if b := got[len(got)-1]; len(got) != 4 || b.number != 4 || !b.stamped || b.uploader != "bob" || fmt.Sprint(b.kinds) != "[.jar]" {
			t.Fatalf("the builds are %+v, want bob's build 4 with his JAR", got)
		}
	})

	t.Run("deploys of one publish at once share a build, of one name at once are builds of their own", func(t *testing.T) {
		e := e.at(t)
		fs := sbtFiles("at once")
		var kinds [][2][]byte
		for _, k := range sbtKinds {
			kinds = append(kinds, [2][]byte{[]byte(sbtDir + "lib_3-0.2.0-SNAPSHOT" + k), fs[k]})
		}
		putAtOnce(t, e, kinds)
		got := e.builds(t)
		if b := got[len(got)-1]; len(got) != 5 || b.uploader != "alice" || fmt.Sprint(b.kinds) != "[.jar .pom javadoc.jar sources.jar]" {
			t.Fatalf("the builds are %+v, want one build 5 with the four files", got)
		}
		seeds := []string{"first of four", "second of four", "third of four", "fourth of four"}
		var jars [][2][]byte
		for _, seed := range seeds {
			jars = append(jars, [2][]byte{[]byte(sbtDir + "lib_3-0.2.0-SNAPSHOT.jar"), sbtFiles(seed)[".jar"]})
		}
		putAtOnce(t, e, jars)
		got = e.builds(t)
		if len(got) != 9 {
			t.Fatalf("the builds are %+v, want builds 6 to 9 of one JAR each", got)
		}
		for _, b := range got[5:] {
			if fmt.Sprint(b.kinds) != "[.jar]" || !b.stamped {
				t.Fatalf("build %d is %+v, want one JAR stamped", b.number, b)
			}
		}
		// Each JAR is read back from its build's path with its own bytes.
		held := map[[32]byte]bool{}
		e.st.Query(`SELECT f.path FROM maven_files f JOIN repositories r ON r.id = f.repo_id
		    WHERE r.key = $1 AND f.artifact_id = 'lib_3' AND f.build_number > 5 AND f.removed_at IS NULL`,
			func(rows pgx.Rows) error {
				var p string
				if err := rows.Scan(&p); err != nil {
					return err
				}
				a := e.get(e.tokC, p)
				if a.Status != http.StatusOK {
					return fmt.Errorf("%s reads %d", p, a.Status)
				}
				held[sha256.Sum256(a.Body)] = true
				return nil
			}, repo)
		for _, seed := range seeds {
			if !held[sha256.Sum256(sbtFiles(seed)[".jar"])] {
				t.Fatalf("the JAR %q was lost", seed)
			}
		}
	})
}

// putAtOnce sends alice's PUT of each path and body at the same moment, one goroutine each, and holds every answer to 201.
func putAtOnce(t *testing.T, e *env, puts [][2][]byte) {
	t.Helper()
	var wg sync.WaitGroup
	failed := make([]error, len(puts))
	for i, p := range puts {
		wg.Go(func() {
			a, err := e.try(http.MethodPut, base+string(p[0]), e.tokA, p[1])
			if err == nil && a.Status != http.StatusCreated {
				err = fmt.Errorf("PUT %s: %d %s", p[0], a.Status, a.Body)
			}
			failed[i] = err
		})
	}
	wg.Wait()
	for _, err := range failed {
		if err != nil {
			t.Fatal(err)
		}
	}
}
