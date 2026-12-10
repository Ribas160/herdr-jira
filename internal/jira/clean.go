package jira

import (
	"strconv"
	"unicode"
	"unicode/utf8"
)

const unicodeEscapeLength = 6

func cleanJSON(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString := false

	for i := 0; i < len(data); {
		size := tokenSize(data[i:], inString)
		token := data[i : i+size]

		if !inString || !isControlToken(token) {
			out = append(out, token...)
		}

		if token[0] == '"' {
			inString = !inString
		}

		i += size
	}

	return out
}

func tokenSize(data []byte, inString bool) int {
	if !inString {
		return 1
	}

	if data[0] != '\\' || len(data) < 2 {
		_, size := utf8.DecodeRune(data)

		return size
	}

	if data[1] == 'u' && len(data) >= unicodeEscapeLength {
		return unicodeEscapeLength
	}

	return 2
}

func isControlToken(token []byte) bool {
	if token[0] != '\\' {
		r, _ := utf8.DecodeRune(token)

		return isControl(r)
	}

	if len(token) == unicodeEscapeLength {
		code, err := strconv.ParseUint(string(token[2:]), 16, 32)

		return err == nil && isControl(rune(code))
	}

	return token[1] == 'b' || token[1] == 'f' || token[1] == 'r'
}

func isControl(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t'
}
