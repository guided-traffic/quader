package cvdtest

import (
	"crypto/rsa"
	"math/big"
	"sync"
)

// The tests' two keys are fixed, so that a test process and the image of the end-to-end legs agree on them: that image trusts their
// public parts (internal/malware/database, build tag e2etestkeys), and the end-to-end case signs its database with them. They are keys
// of the tests only, written here in full; no installation trusts them.
//
// legacyP and legacyQ are the primes of the tests' key of the legacy check (1024 bits); indexP and indexQ those of the key of the index
// check (2048 bits). The public exponent of both is 65537.
const (
	legacyP = "1303347098689999920498111957750795906777109540274443590664577013600483871694190453819475661891774517" +
		"9253561714947179905420317037706965240924785325299036943"
	legacyQ = "1054649988822300115033504832912545858627007243400891140939244084481249650599243400814595401915037618" +
		"2312083569478590966867425674953134245938535762888481279"
	indexP = "1784043680674927363778907595206188502745092712806218530564924028855592399208855384949023419993779774" +
		"0433939197142894579218314658677089163831730194563096220869091928758276585072029003867522645429361481" +
		"2040139839429695179874940587749624490390558549614185829218458917406052175209572971506329919107317034" +
		"732308239"
	indexQ = "1780372310393932051981330737043767857344605576458903533833152139735703960692954622578932179178137708" +
		"2119950193620257901975655078498090298036825555972789390926957626358241951469284171211513065098544347" +
		"3496097163396867118625375288396998971928337592447428927332462380757508814055659678014215426854455835" +
		"301713527"
)

// keyOf builds the key of the primes p and q with the exponent 65537.
func keyOf(p, q string) *rsa.PrivateKey {
	bp, _ := new(big.Int).SetString(p, 10)
	bq, _ := new(big.Int).SetString(q, 10)
	n := new(big.Int).Mul(bp, bq)
	phi := new(big.Int).Mul(new(big.Int).Sub(bp, big.NewInt(1)), new(big.Int).Sub(bq, big.NewInt(1)))
	k := &rsa.PrivateKey{PublicKey: rsa.PublicKey{N: n, E: 65537}, D: new(big.Int).ModInverse(big.NewInt(65537), phi), Primes: []*big.Int{bp, bq}}
	k.Precompute()
	if err := k.Validate(); err != nil {
		panic("cvdtest: " + err.Error())
	}
	return k
}

var (
	testKey      = sync.OnceValue(func() *rsa.PrivateKey { return keyOf(legacyP, legacyQ) })
	testIndexKey = sync.OnceValue(func() *rsa.PrivateKey { return keyOf(indexP, indexQ) })
)

// Key is the tests' key of ClamAV's legacy check. Its public part (N and E) is what a test hands the database task's seam for ClamAV's
// key (malware-scanning.md R-MAL-033); the containers Signed writes verify against it and against no key of ClamAV's.
func Key() *rsa.PrivateKey { return testKey() }

// IndexKey is the tests' key of ClamAV's index check (2048 bits, as cli_versig2 needs). Its public part is what a test hands the
// database task's seam for ClamAV's key of the index; the indexes SignedLocal writes verify against it and against no key of ClamAV's.
func IndexKey() *rsa.PrivateKey { return testIndexKey() }
