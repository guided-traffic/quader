package version

// The reference vectors of Maven's own tests, copied as tables.
//
// resolverPairs is maven-resolver-util/src/test/resources/version-comparison.csv of Maven Resolver 2.0.27 (the resolver of Maven
// 3.10.3), the table its GenericVersionTest reads, grouped by the case each row belongs to; resolverSequences and resolverPairsMore are
// the other cases of that GenericVersionTest. comparableSequences and comparablePairs are the cases of maven-artifact's
// ComparableVersionTest of Maven 3.9.11, with every pair of a sequence ordered; comparableExceptions are the 5 of its 655 pairs the
// resolver orders otherwise (each a hyphen before a number, which ComparableVersion reads as a sub-list and the resolver as a
// delimiter), with the resolver's answer, run with both on 2026-12-13.

const (
	lt = -1
	eq = 0
	gt = 1
)

type pair struct {
	a    string
	want int
	b    string
}

var resolverPairs = []pair{
	// testEmptyVersion
	{"0", eq, ""},
	// testEdgeCase_1_2
	{"ga.ga.foo", lt, "foo"},
	// testEdgeCase_2_1
	{"0.foo.1.2.3", gt, "foo.1.2.3"},
	{"0.foo", gt, "foo"},
	{"1.0.0-foo", eq, "1-foo"},
	{"1.0.0-ga-foo", lt, "1-foo"},
	{"1.0.0-ga-foo", eq, "1-ga-foo"},
	{"1.0.0.final-foo", lt, "1-foo"},
	{"1.0.0.final-foo", eq, "1-final-foo"},
	// testEdgeCase_2_3
	{"1.ga", eq, "1.0"},
	{"ga.1", lt, "0.1"},
	{"1.ga.1", lt, "1.0.1"},
	// testEdgeCase_2_4
	{"1.0.final.1", lt, "1.0.1.final"},
	// testQualifier
	{"1.0.0.a1", lt, "1.0.0.b1"},
	{"1.0.0.b1", lt, "1.0.0.m1"},
	{"1.0.0.m1", lt, "1.0.0.rc"},
	{"1.0.0.rc", lt, "1.0.0-SNAPSHOT"},
	{"1.0.0-SNAPSHOT", lt, "1.0.0"},
	{"1.0.0.ga", eq, "1.0.0.final"},
	{"1.0.0.final", eq, "1.0.0.release"},
	{"1.0.0.final", lt, "1.0.0.sp"},
	{"1.0.0", lt, "1.0.0.sp"},
	// testNumericOrdering
	{"2", lt, "10"},
	{"1.2", lt, "1.10"},
	{"1.0.2", lt, "1.0.10"},
	{"1.0.0.2", lt, "1.0.0.10"},
	{"1.0.20101206.111434.1", lt, "1.0.20101206.111435.1"},
	{"1.0.20101206.111434.2", lt, "1.0.20101206.111434.10"},
	// testDelimiters
	{"1.0", eq, "1-0"},
	{"1.0", eq, "1_0"},
	{"1.a", eq, "1a"},
	// testLeadingZerosAreSemanticallyIrrelevant
	{"1", eq, "01"},
	{"1.2", eq, "1.002"},
	{"1.2.3", eq, "1.2.0003"},
	{"1.2.3.4", eq, "1.2.3.00004"},
	// testTrailingZerosAreSemanticallyIrrelevant
	{"1", eq, "1.0.0.0.0.0.0.0.0.0.0.0.0.0"},
	{"1", eq, "1-0-0-0-0-0-0-0-0-0-0-0-0-0"},
	{"1", eq, "1.0-0.0-0.0-0.0-0.0-0.0-0.0"},
	{"1", eq, "1.0000000000000"},
	{"1.0", eq, "1.0.0"},
	// testTrailingZerosBeforeQualifierAreSemanticallyIrrelevant
	{"1.0_ga", eq, "1.0.0_ga"},
	{"1.0-ga", eq, "1.0.0-ga"},
	{"1.0.ga", eq, "1.0.0.ga"},
	{"1.0ga", eq, "1.0.0ga"},
	{"1.0-alpha", eq, "1.0.0-alpha"},
	{"1.0.alpha", eq, "1.0.0.alpha"},
	{"1.0alpha", eq, "1.0.0alpha"},
	{"1.0-alpha-snapshot", eq, "1.0.0-alpha-snapshot"},
	{"1.0.alpha.snapshot", eq, "1.0.0.alpha.snapshot"},
	{"1.x.0-alpha", eq, "1.x.0.0-alpha"},
	{"1.x.0.alpha", eq, "1.x.0.0.alpha"},
	{"1.x.0-alpha-snapshot", eq, "1.x.0.0-alpha-snapshot"},
	{"1.x.0.alpha.snapshot", eq, "1.x.0.0.alpha.snapshot"},
	// testTrailingDelimitersAreSemanticallyIrrelevant
	{"1", eq, "1............."},
	{"1", eq, "1-------------"},
	{"1.0", eq, "1............."},
	{"1.0", eq, "1-------------"},
	{"1.0", eq, "1_______"},
	// testInitialDelimiters
	{"0.1", eq, ".1"},
	{"0.0.1", eq, "..1"},
	{"0.1", eq, "-1"},
	{"0.0.1", eq, "--1"},
	{"0.1", eq, "_1"},
	// testConsecutiveDelimiters
	{"1.0.1", eq, "1..1"},
	{"1.0.0.1", eq, "1...1"},
	{"1.0.1", eq, "1--1"},
	{"1.0.0.1", eq, "1---1"},
	// testUnlimitedNumberOfVersionComponents
	{"1.0.1.2.3.4.5.6.7.8.9.0.1.2.10", gt, "1.0.1.2.3.4.5.6.7.8.9.0.1.2.3"},
	// testUnlimitedNumberOfDigitsInNumericComponent
	{"1.1234567890123456789012345678901", gt, "1.123456789012345678901234567891"},
	// testTransitionFromDigitToLetterAndViceVersaIsEquivalentToDelimiter
	{"1alpha10", eq, "1.alpha.10"},
	{"1alpha10", eq, "1-alpha-10"},
	{"1.alpha10", gt, "1.alpha2"},
	{"10alpha", gt, "1alpha"},
	// testWellKnownQualifierOrdering
	{"1-alpha1", eq, "1-a1"},
	{"1-alpha", lt, "1-beta"},
	{"1-beta1", eq, "1-b1"},
	{"1-beta", lt, "1-milestone"},
	{"1-milestone1", eq, "1-m1"},
	{"1-milestone", lt, "1-rc"},
	{"1-rc", eq, "1-cr"},
	{"1-rc", lt, "1-snapshot"},
	{"1-snapshot", lt, "1"},
	{"1", eq, "1-ga"},
	{"1", eq, "1.ga.0.ga"},
	{"1.0", eq, "1-ga"},
	{"1", eq, "1-ga.ga"},
	{"1", eq, "1-ga-ga"},
	{"A", eq, "A.ga.ga"},
	{"A", eq, "A-ga-ga"},
	{"1", eq, "1-final"},
	{"1", eq, "1-release"},
	{"1", lt, "1-sp"},
	{"A.rc.1", lt, "A.ga.1"},
	{"A.sp.1", gt, "A.ga.1"},
	{"A.rc.x", lt, "A.ga.x"},
	{"A.sp.x", gt, "A.ga.x"},
	// testWellKnownQualifierVersusUnknownQualifierOrdering
	{"1-abc", gt, "1-alpha"},
	{"1-abc", gt, "1-beta"},
	{"1-abc", gt, "1-milestone"},
	{"1-abc", gt, "1-rc"},
	{"1-abc", gt, "1-snapshot"},
	{"1-abc", gt, "1"},
	{"1-abc", gt, "1-sp"},
	// testWellKnownSingleCharQualifiersOnlyRecognizedIfImmediatelyFollowedByNumber
	{"1.0a", gt, "1.0"},
	{"1.0-a", gt, "1.0"},
	{"1.0.a", gt, "1.0"},
	{"1.0b", gt, "1.0"},
	{"1.0-b", gt, "1.0"},
	{"1.0.b", gt, "1.0"},
	{"1.0m", gt, "1.0"},
	{"1.0-m", gt, "1.0"},
	{"1.0.m", gt, "1.0"},
	{"1.0a1", lt, "1.0"},
	{"1.0-a1", lt, "1.0"},
	{"1.0.a1", lt, "1.0"},
	{"1.0b1", lt, "1.0"},
	{"1.0-b1", lt, "1.0"},
	{"1.0.b1", lt, "1.0"},
	{"1.0m1", lt, "1.0"},
	{"1.0-m1", lt, "1.0"},
	{"1.0.m1", lt, "1.0"},
	{"1.0a.1", gt, "1.0"},
	{"1.0a-1", gt, "1.0"},
	{"1.0b.1", gt, "1.0"},
	{"1.0b-1", gt, "1.0"},
	{"1.0m.1", gt, "1.0"},
	{"1.0m-1", gt, "1.0"},
	// testUnknownQualifierOrdering
	{"1-abc", lt, "1-abcd"},
	{"1-abc", lt, "1-bcd"},
	{"1-abc", gt, "1-aac"},
	// testCaseInsensitiveOrderingOfQualifiers
	{"1.alpha", eq, "1.ALPHA"},
	{"1.alpha", eq, "1.Alpha"},
	{"1.beta", eq, "1.BETA"},
	{"1.beta", eq, "1.Beta"},
	{"1.milestone", eq, "1.MILESTONE"},
	{"1.milestone", eq, "1.Milestone"},
	{"1.rc", eq, "1.RC"},
	{"1.rc", eq, "1.Rc"},
	{"1.cr", eq, "1.CR"},
	{"1.cr", eq, "1.Cr"},
	{"1.snapshot", eq, "1.SNAPSHOT"},
	{"1.snapshot", eq, "1.Snapshot"},
	{"1.ga", eq, "1.GA"},
	{"1.ga", eq, "1.Ga"},
	{"1.final", eq, "1.FINAL"},
	{"1.final", eq, "1.Final"},
	{"1.release", eq, "1.RELEASE"},
	{"1.release", eq, "1.Release"},
	{"1.sp", eq, "1.SP"},
	{"1.sp", eq, "1.Sp"},
	{"1.unknown", eq, "1.UNKNOWN"},
	{"1.unknown", eq, "1.Unknown"},
	// testHypenBeforeUnderscoreDotOrder
	{"1.0.0-1", eq, "1.0.0_1"},
	{"1.0.0-1", eq, "1.0.0.1"},
	{"1.0.0_1", eq, "1.0.0.1"},
	// testQualifierVersusNumberOrdering
	{"1-ga", lt, "1-1"},
	{"1.ga", lt, "1.1"},
	{"1-ga", eq, "1.0"},
	{"1.ga", eq, "1.0"},
	{"1-ga-1", lt, "1-0-1"},
	{"1.ga.1", lt, "1.0.1"},
	{"1.sp", gt, "1.0"},
	{"1.sp", lt, "1.1"},
	{"1-abc", lt, "1-1"},
	{"1.abc", lt, "1.1"},
	{"1-xyz", lt, "1-1"},
	{"1.xyz", lt, "1.1"},
	// testMinimumSegment
	{"1.min", lt, "1.0-alpha-1"},
	{"1.min", lt, "1.0-SNAPSHOT"},
	{"1.min", lt, "1.0"},
	{"1.min", lt, "1.9999999999"},
	{"1.min", eq, "1.MIN"},
	{"1.min", gt, "0.99999"},
	{"1.min", gt, "0.max"},
	// testMaximumSegment
	{"1.max", gt, "1.0-alpha-1"},
	{"1.max", gt, "1.0-SNAPSHOT"},
	{"1.max", gt, "1.0"},
	{"1.max", gt, "1.9999999999"},
	{"1.max", eq, "1.MAX"},
	{"1.max", lt, "2.0-alpha-1"},
	{"1.max", lt, "2.min"},
	// testCompareLettersToNumbers
	{"1.7", gt, "J"},
	// testCompareDigitToLetter
	{"7", gt, "J"},
	{"7", gt, "c"},
	// testLexicographicOrder
	{"zebra", gt, "aardvark"},
	{"ζέβρα", gt, "zebra"},
}

// resolverPairsMore are GenericVersionTest's cases outside the table: testEdgeCase_1_1 and testEdgeCase_2_2 (equal in Resolver 1.x,
// distinct now; the direction is the resolver's), testNonAsciiDigits and testCaseInsensitiveOrderingOfQualifiersIsLocaleIndependent.
var resolverPairsMore = []pair{
	{"0.0.0.ga.ga.foo", gt, "foo"},
	{"foo", lt, "0.0.0.0.0.foo"},
	{"0.0.0.ga.ga.foo", lt, "0.0.0.0.0.foo"},
	{"1", gt, "٨"},
	{"9", gt, "٨"},
	{"1-abcdefghijklmnopqrstuvwxyz", eq, "1-ABCDEFGHIJKLMNOPQRSTUVWXYZ"},
}

// resolverSequences are GenericVersionTest.testVersionEvolution: every version is below each one after it.
var resolverSequences = [][]string{
	{
		"0.9.9-SNAPSHOT", "0.9.9", "0.9.10-SNAPSHOT", "0.9.10", "1.0-alpha-2-SNAPSHOT", "1.0-alpha-2", "1.0-alpha-10-SNAPSHOT",
		"1.0-alpha-10", "1.0-beta-1-SNAPSHOT", "1.0-beta-1", "1.0-rc-1-SNAPSHOT", "1.0-rc-1", "1.0-SNAPSHOT", "1.0",
		"1.0-sp-1-SNAPSHOT", "1.0-sp-1", "1.0.1-alpha-1-SNAPSHOT", "1.0.1-alpha-1", "1.0.1-beta-1-SNAPSHOT", "1.0.1-beta-1",
		"1.0.1-rc-1-SNAPSHOT", "1.0.1-rc-1", "1.0.1-SNAPSHOT", "1.0.1", "1.1-SNAPSHOT", "1.1",
	},
	{"1.0-alpha", "1.0", "1.0-1"},
	{"1.0.alpha", "1.0", "1.0-1"},
	{"1.0-alpha", "1.0", "1.0.1"},
	{"1.0.alpha", "1.0", "1.0.1"},
}

// comparableSequences are ComparableVersionTest's VERSIONS_QUALIFIER and VERSIONS_NUMBER.
var comparableSequences = [][]string{
	{
		"1-alpha2snapshot", "1-alpha2", "1-alpha-123", "1-beta-2", "1-beta123", "1-m2", "1-m11", "1-rc", "1-cr2", "1-rc123",
		"1-SNAPSHOT", "1", "1-sp", "1-sp2", "1-sp123", "1-abc", "1-def", "1-pom-1", "1-1-snapshot", "1-1", "1-2", "1-123",
	},
	{
		"2.0", "2.0.a", "2-1", "2.0.2", "2.0.123", "2.1.0", "2.1-a", "2.1b", "2.1-c", "2.1-1", "2.1.0.1", "2.2",
		"2.123", "11.a2", "11.a11", "11.b2", "11.b11", "11.m2", "11.m11", "11", "11.a", "11b", "11c", "11m",
	},
}

// comparableExceptions are the pairs of comparableSequences the resolver orders otherwise, with its answer.
var comparableExceptions = map[[2]string]int{
	{"2-1", "2.0.2"}:     gt,
	{"2-1", "2.0.123"}:   gt,
	{"2-1", "2.1.0"}:     eq,
	{"2.1-1", "2.1.0.1"}: gt,
}

// comparablePairs are ComparableVersionTest's testVersionsEqual, testVersionComparing, testMng5568, testMng6572, testMng6964 and
// testLocaleIndependent; testVersionEqualWithLeadingZeroes, testVersionZeroEqualWithLeadingZeroes and testMng7644 are written as loops
// in comparableGenerated. {"2.0-1", eq, "2.0.1"} is an exception: ComparableVersion orders it lt.
var comparablePairs = []pair{
	{"1", eq, "1"},
	{"1", eq, "1.0"},
	{"1", eq, "1.0.0"},
	{"1.0", eq, "1.0.0"},
	{"1", eq, "1-0"},
	{"1", eq, "1.0-0"},
	{"1.0", eq, "1.0-0"},
	{"1a", eq, "1-a"},
	{"1a", eq, "1.0-a"},
	{"1a", eq, "1.0.0-a"},
	{"1.0a", eq, "1-a"},
	{"1.0.0a", eq, "1-a"},
	{"1x", eq, "1-x"},
	{"1x", eq, "1.0-x"},
	{"1x", eq, "1.0.0-x"},
	{"1.0x", eq, "1-x"},
	{"1.0.0x", eq, "1-x"},
	{"1ga", eq, "1"},
	{"1release", eq, "1"},
	{"1final", eq, "1"},
	{"1cr", eq, "1rc"},
	{"1a1", eq, "1-alpha-1"},
	{"1b2", eq, "1-beta-2"},
	{"1m3", eq, "1-milestone-3"},
	{"1X", eq, "1x"},
	{"1A", eq, "1a"},
	{"1B", eq, "1b"},
	{"1M", eq, "1m"},
	{"1Ga", eq, "1"},
	{"1GA", eq, "1"},
	{"1RELEASE", eq, "1"},
	{"1release", eq, "1"},
	{"1RELeaSE", eq, "1"},
	{"1Final", eq, "1"},
	{"1FinaL", eq, "1"},
	{"1FINAL", eq, "1"},
	{"1Cr", eq, "1Rc"},
	{"1cR", eq, "1rC"},
	{"1m3", eq, "1Milestone3"},
	{"1m3", eq, "1MileStone3"},
	{"1m3", eq, "1MILESTONE3"},
	{"1", lt, "2"},
	{"1.5", lt, "2"},
	{"1", lt, "2.5"},
	{"1.0", lt, "1.1"},
	{"1.1", lt, "1.2"},
	{"1.0.0", lt, "1.1"},
	{"1.0.1", lt, "1.1"},
	{"1.1", lt, "1.2.0"},
	{"1.0-alpha-1", lt, "1.0"},
	{"1.0-alpha-1", lt, "1.0-alpha-2"},
	{"1.0-alpha-1", lt, "1.0-beta-1"},
	{"1.0-beta-1", lt, "1.0-SNAPSHOT"},
	{"1.0-SNAPSHOT", lt, "1.0"},
	{"1.0-alpha-1-SNAPSHOT", lt, "1.0-alpha-1"},
	{"1.0", lt, "1.0-1"},
	{"1.0-1", lt, "1.0-2"},
	{"1.0.0", lt, "1.0-1"},
	{"2.0-1", eq, "2.0.1"},
	{"2.0.1-klm", lt, "2.0.1-lmn"},
	{"2.0.1", lt, "2.0.1-xyz"},
	{"2.0.1", lt, "2.0.1-123"},
	{"2.0.1-xyz", lt, "2.0.1-123"},
	{"6.1.0rc3", lt, "6.1.0"},
	{"6.1.0rc3", lt, "6.1H.5-beta"},
	{"6.1.0", lt, "6.1H.5-beta"},
	{"20190126.230843", lt, "1234567890.12345"},
	{"1234567890.12345", lt, "123456789012345.1H.5-beta"},
	{"20190126.230843", lt, "123456789012345.1H.5-beta"},
	{"123456789012345.1H.5-beta", lt, "12345678901234567890.1H.5-beta"},
	{"1234567890.12345", lt, "12345678901234567890.1H.5-beta"},
	{"20190126.230843", lt, "12345678901234567890.1H.5-beta"},
	{"1-0.alpha", lt, "1"},
	{"1-0.beta", lt, "1"},
	{"1-0.alpha", lt, "1-0.beta"},
	{"1-abcdefghijklmnopqrstuvwxyz", eq, "1-ABCDEFGHIJKLMNOPQRSTUVWXYZ"},
}
