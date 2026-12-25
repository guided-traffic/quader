package openpgp

import (
	"bytes"
	"io"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
)

const (
	typePublicKey  = "PGP PUBLIC KEY BLOCK"
	typePrivateKey = "PGP PRIVATE KEY BLOCK"
	typeSignature  = "PGP SIGNATURE"
)

const (
	armorBegin = "-----BEGIN PGP "
	armorEnd   = "\n-----END PGP "
)

// armorEncode writes the packets that write produces as one armor block of the type, without version or comment headers.
func armorEncode(blockType string, write func(io.Writer) error) ([]byte, error) {
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, blockType, nil)
	if err != nil {
		return nil, err
	}
	if err := write(w); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// splitArmor cuts text into its armor blocks. Anything between the blocks but white space is refused: the input is a key or a
// signature, and a stray line would be silently dropped by a lenient reader.
func splitArmor(data []byte) ([][]byte, error) {
	var blocks [][]byte
	rest := data
	for {
		rest = bytes.TrimLeft(rest, " \t\r\n")
		if len(rest) == 0 {
			return blocks, nil
		}
		if !bytes.HasPrefix(rest, []byte(armorBegin)) {
			return nil, invalid("text outside an armored block")
		}
		block, after, err := cutBlock(rest)
		if err != nil {
			return nil, err
		}
		blocks, rest = append(blocks, block), after
	}
}

// cutBlock cuts the armor block text starts with from what follows its end line.
func cutBlock(text []byte) (block, after []byte, err error) {
	i := bytes.Index(text, []byte(armorEnd))
	if i < 0 {
		return nil, nil, invalid("an armored block is not closed")
	}
	end := len(text)
	if j := bytes.IndexByte(text[i+1:], '\n'); j >= 0 {
		end = i + 1 + j
	}
	if line := bytes.TrimRight(text[i+1:end], " \t\r"); !bytes.HasSuffix(line, []byte("-----")) {
		return nil, nil, invalid("text after the end of an armored block")
	}
	return text[:end], text[end:], nil
}

// splitPasted cuts a published key file into its armor blocks and passes over the text around them, as every OpenPGP reader does: a
// distribution puts a listing of the key before the block. A block begins at the start of a line. A secret key around the blocks is
// refused, because the text is stored as it was pasted.
func splitPasted(data []byte) ([][]byte, error) {
	var blocks [][]byte
	for rest := data; len(rest) > 0; {
		line, after, _ := bytes.Cut(rest, []byte("\n"))
		if begin := bytes.TrimLeft(rest, " \t"); bytes.HasPrefix(begin, []byte(armorBegin)) {
			block, behind, err := cutBlock(begin)
			if err != nil {
				return nil, err
			}
			blocks, rest = append(blocks, block), behind
			continue
		}
		if bytes.Contains(line, []byte("PRIVATE KEY-----")) || bytes.Contains(line, []byte("PRIVATE KEY BLOCK-----")) {
			return nil, errSecretBlock()
		}
		rest = after
	}
	return blocks, nil
}

// ArmoredBlocks is the armored blocks of a key file, each byte for byte as it stands there, without the text around them; a file without
// such text is returned as it is.
func ArmoredBlocks(text []byte) ([]byte, error) {
	if _, err := splitArmor(text); err == nil {
		return text, nil
	}
	blocks, err := splitPasted(text)
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, b := range blocks {
		out = append(append(out, b...), '\n')
	}
	return out, nil
}

// armorDecode decodes one armor block of the wanted type to its binary packets, at most max bytes of them.
func armorDecode(block []byte, wantType string, max int) ([]byte, error) {
	b, err := armor.Decode(bytes.NewReader(block))
	if err != nil {
		return nil, invalid("armor: %v", err)
	}
	if b.Type != wantType {
		return nil, invalid("expected %q, got %q", wantType, b.Type)
	}
	body, err := io.ReadAll(io.LimitReader(b.Body, int64(max)+1))
	if err != nil {
		return nil, invalid("armor: %v", err)
	}
	if len(body) > max {
		return nil, invalid("armored data is too large")
	}
	return body, nil
}

// tooMany is the error of a count over its bound.
func tooMany(what string, n, limit int) error {
	return invalid("%d %s, at most %d", n, what, limit)
}
