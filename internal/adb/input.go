package adb

import (
	"errors"
	"fmt"
	"strings"
)

// keycodeEnter is KEYCODE_ENTER, the key a HID barcode scanner appends.
const keycodeEnter = "66"

// ErrUnsupportedText marks text that `input text` cannot type.
var ErrUnsupportedText = errors.New("文本包含无法输入的字符")

// quoteInputText turns text into one argument for `input text` as it must be
// written in the *device* shell.
//
// adb joins its arguments and hands them to `sh -c` on the device, so shell
// metacharacters (& | ; $ ( ) ...) have to be neutralised with single quotes.
// `input text` itself has one escape of its own: "%s" stands for a space.
//
// `input text` can only inject printable ASCII; anything else is silently
// dropped or garbled by Android, so it is rejected up front instead.
func quoteInputText(text string) (string, error) {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range text {
		switch {
		case r == ' ':
			b.WriteString("%s")
		case r == '\'':
			b.WriteString(`'\''`)
		case r > ' ' && r <= '~':
			b.WriteRune(r)
		default:
			return "", fmt.Errorf("%w: %q 无法通过 adb input text 输入(仅支持可见 ASCII 字符)", ErrUnsupportedText, r)
		}
	}
	b.WriteByte('\'')
	return b.String(), nil
}
