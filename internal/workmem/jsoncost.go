package workmem

const (
	// jsonValueBytes is what the parse of a JSON document into nodes is charged for each value: 230 to 570 bytes were measured with
	// the readers of a manifest (architecture.md Q-ARCH-169340).
	jsonValueBytes = 600
	// maxJSONValues is where the count ends: the readers that are charged so stop at this many values themselves.
	maxJSONValues = 100_000
)

// JSONCost is what the parse of the JSON document data into nodes is charged before it starts: 600 bytes for each of its values, a key
// counted with its value, up to 100,000 of them, and twice the bytes. It counts in one pass and keeps nothing; the count of a document
// that is no JSON is of no meaning, and its parse ends where the document does.
func JSONCost(data []byte) int64 {
	return jsonValueBytes*int64(countJSON(data)) + 2*int64(len(data))
}

// countJSON counts the values of data: the document's own, and in each container that is not empty one more than its commas.
func countJSON(data []byte) int {
	values, opened := 1, false
	for i := 0; i < len(data) && values < maxJSONValues; i++ {
		switch c := data[i]; c {
		case ' ', '\t', '\n', '\r':
			continue
		case '}', ']':
			opened = false
			continue
		default:
			if opened {
				values++
				opened = false
			}
			switch c {
			case '"':
				i = stringEnd(data, i+1)
			case '{', '[':
				opened = true
			case ',':
				values++
			}
		}
	}
	return values
}

// stringEnd is the index of the quote that ends the string whose text starts at i, or the end of data.
func stringEnd(data []byte, i int) int {
	for ; i < len(data) && data[i] != '"'; i++ {
		if data[i] == '\\' {
			i++
		}
	}
	return i
}
