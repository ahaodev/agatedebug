package serialio

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// DefaultSignal is the payload sent when the user does not customise it.
const DefaultSignal = "1010"

// Encoding says how the payload text is turned into bytes.
type Encoding string

const (
	// EncodingText sends the characters as typed ("1010" -> 31 30 31 30).
	EncodingText Encoding = "text"
	// EncodingHex reads hexadecimal byte values ("0A 1F" -> 0A 1F).
	EncodingHex Encoding = "hex"
)

// LineEnding is the terminator appended after the payload.
type LineEnding string

const (
	EndingNone LineEnding = "none"
	EndingCR   LineEnding = "cr"
	EndingLF   LineEnding = "lf"
	EndingCRLF LineEnding = "crlf"
)

var lineEndings = map[LineEnding]string{
	EndingNone: "",
	EndingCR:   "\r",
	EndingLF:   "\n",
	EndingCRLF: "\r\n",
}

// EncodePayload converts user input into the bytes to write.
func EncodePayload(input string, enc Encoding, end LineEnding) ([]byte, error) {
	terminator, ok := lineEndings[end]
	if !ok {
		return nil, fmt.Errorf("未知的行结束符: %q", end)
	}

	var data []byte
	switch enc {
	case EncodingText:
		data = []byte(input)
	case EncodingHex:
		decoded, err := decodeHex(input)
		if err != nil {
			return nil, err
		}
		data = decoded
	default:
		return nil, fmt.Errorf("未知的编码方式: %q", enc)
	}

	data = append(data, terminator...)
	if len(data) == 0 {
		return nil, fmt.Errorf("发送内容为空")
	}
	return data, nil
}

// decodeHex accepts "0A1F", "0A 1F", "0x0A,0x1F" and similar spellings.
func decodeHex(input string) ([]byte, error) {
	cleaner := strings.NewReplacer("0x", "", "0X", "", " ", "", ",", "", "\t", "", "\n", "", "\r", "")
	cleaned := cleaner.Replace(input)
	data, err := hex.DecodeString(cleaned)
	if err != nil {
		return nil, fmt.Errorf("十六进制内容无效 %q: %w", input, err)
	}
	return data, nil
}
