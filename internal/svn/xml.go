package svn

import (
	"bytes"
	"encoding/xml"
	"reflect"
	"strings"
	"unicode/utf8"
)

// svn writes some text into its XML output exactly as it found it — the path of
// an unversioned file, notably — and a control character there is one XML does
// not allow, so encoding/xml rejects the whole document. One stray file name
// would then fail every status load. unmarshalXML shields those characters from
// the decoder and restores them in the decoded strings, which must keep them: a
// path is how svn and the file system find the file again.
//
// The shielding is reversible for any input: xmlShield introduces each shielded
// rune with xmlShield itself, and a literal xmlShield in the data is doubled.
const (
	xmlShield     = '\uE000' // private use; opens every shielded rune
	xmlShieldBase = '\uE100' // a control character c is shielded as xmlShieldBase+c
)

var xmlShieldBytes = []byte(string(xmlShield))

// unmarshalXML is xml.Unmarshal for svn's output, tolerating the control
// characters svn passes through unescaped.
func unmarshalXML(data []byte, v any) error {
	if !needsShield(data) {
		return xml.Unmarshal(data, v)
	}
	if err := xml.Unmarshal(shieldXML(data), v); err != nil {
		return err
	}
	unshieldStrings(reflect.ValueOf(v))
	return nil
}

// xmlForbidden reports whether XML 1.0 forbids r in a document.
func xmlForbidden(r rune) bool { return r < ' ' && r != '\t' && r != '\n' && r != '\r' }

func needsShield(data []byte) bool {
	for _, c := range data {
		if xmlForbidden(rune(c)) {
			return true
		}
	}
	return bytes.Contains(data, xmlShieldBytes)
}

func shieldXML(data []byte) []byte {
	out := make([]byte, 0, len(data)+16)
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		switch {
		case r == xmlShield:
			out = utf8.AppendRune(utf8.AppendRune(out, xmlShield), xmlShield)
		case xmlForbidden(r):
			out = utf8.AppendRune(utf8.AppendRune(out, xmlShield), xmlShieldBase+r)
		default:
			out = append(out, data[:size]...)
		}
		data = data[size:]
	}
	return out
}

func unshield(s string) string {
	if !strings.ContainsRune(s, xmlShield) {
		return s
	}
	out := make([]rune, 0, len(s))
	rs := []rune(s)
	for j := 0; j < len(rs); j++ {
		if rs[j] == xmlShield && j+1 < len(rs) {
			j++
			if rs[j] != xmlShield {
				out = append(out, rs[j]-xmlShieldBase)
				continue
			}
		}
		out = append(out, rs[j])
	}
	return string(out)
}

// unshieldStrings restores every string reachable from v in place.
func unshieldStrings(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			unshieldStrings(v.Elem())
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				unshieldStrings(v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			unshieldStrings(v.Index(i))
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString(unshield(v.String()))
		}
	}
}
