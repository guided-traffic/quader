package registry

// hexPMRootKeys are hex.pm's three root keys, ECDSA P-384, as hex_core 0.22.0's src/hex_core.erl compiles them in
// (HEXPM_ROOT_KEYS, from https://hex.pm/docs/public_keys).
const hexPMRootKeys = `-----BEGIN PUBLIC KEY-----
MHYwEAYHKoZIzj0CAQYFK4EEACIDYgAEnlCjUIrDO5cr8pFCWnWKpCRZisCheOTn
t62BsIIsE5TOoP9jcwJ1wmGOEaXN28gbhamkBoItm0APbxkRbcdgTxZdtbFkvOAF
/vq9dmxjPja7cz64AVjQn0dXuObgIMLi
-----END PUBLIC KEY-----
-----BEGIN PUBLIC KEY-----
MHYwEAYHKoZIzj0CAQYFK4EEACIDYgAE4dKUMP5hteBmf4XrZi8ELqDiLkO38ww5
UOPoig+LvpHBXnDgVG7fOMWmgP7FFJaV7dOxCYdEGrVRhZYybVpZCfhUzpfIcJPs
cZ1e9DG67fltCDpSzUU1PPx5+5bI9cf3
-----END PUBLIC KEY-----
-----BEGIN PUBLIC KEY-----
MHYwEAYHKoZIzj0CAQYFK4EEACIDYgAE+J4+nS1KQoGW2+Y7/ZaHpqbKPAfHZNp2
FXg7GTEzrvGgP7eo0NM9MEv5yxD2IsAPw9Rtz+URpS2GZcXMg6ETIr01MfZkTX4j
CbRfoN0A1dYcYoroPyj4rIi/PV2+2HxW
-----END PUBLIC KEY-----
`

// HexPMRootKeysPEM is the text of hex.pm's root keys: what the preset hex-pm carries as hex.upstreamRootKeys (R-HEX-016, R-HEX-018).
func HexPMRootKeysPEM() string { return hexPMRootKeys }

// HexPM returns hex.pm's root keys with hex_core 0.22.0's threshold of 2 and lowest intermediate key list version of 3
// (repo_root_threshold, repo_min_key_list_version of hex_core:default_config/0).
func HexPM() RootKeys {
	keys, err := ParseRootKeys([]byte(hexPMRootKeys))
	if err != nil {
		panic(err) // a constant of this file
	}
	return RootKeys{Keys: keys, Threshold: 2, MinVersion: 3}
}
