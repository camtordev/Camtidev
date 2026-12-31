package codemap

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var (
	amount = regexp.MustCompile(`(?i)(\d[\d_]*(?:\.\d+)?)\s*\.?\s*` +
		`(kilobytes?|megabytes?|gigabytes?|kb|mb|gb|k|m|g)\b`)
	product  = regexp.MustCompile(`\d[\d_]*(?:\s*\*\s*\d[\d_]*)+`)
	number10 = regexp.MustCompile(`\d[\d_]*`)
	constant = regexp.MustCompile(`\b[A-Z][A-Z0-9_]{2,}\b`)
)

// mentions reports whether a piece of code names a field, however it writes it: group-level, groupLevel or Group Level.
func mentions(code, field string) bool {
	return strings.Contains(onlyLetters(code), onlyLetters(baseName(field)))
}

var literal = regexp.MustCompile("\"([^\"\\n]{6,})\"|'([^'\\n]{6,})'|`([^`\\n]{6,})`")

// said reports whether a piece of code has a message: whole, or a fixed part of it that the code joins with the name
// of the field, as $field . " can't be blank".
func said(code, message string) bool {
	if strings.Contains(code, message) {
		return true
	}
	for _, m := range literal.FindAllStringSubmatch(code, -1) {
		if part := onlyLetters(m[1] + m[2] + m[3]); len(part) >= 6 && strings.Contains(onlyLetters(message), part) {
			return true
		}
	}
	return false
}

func onlyLetters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// hasAll reports whether each part of a value is next to the line that proves it: the text itself, the same number
// written in another way (999_999, 3.megabytes, 2 * 1024) or a constant that all the code sent gives that value.
func hasAll(near, code, value string) bool {
	var numbers []string
	for _, v := range strings.Split(value, ",") {
		v = strings.TrimSpace(v)
		if strings.Contains(near, v) {
			continue
		}
		if numbers == nil {
			numbers = append(numbersOf(near), constantsOf(near, code)...)
		}
		if n, err := strconv.ParseFloat(v, 64); err != nil || !slices.Contains(numbers, plainNumber(n)) {
			return false
		}
	}
	return true
}

func plainNumber(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

// numbersOf are the numbers of a code, with their units and their products calculated.
func numbersOf(code string) []string {
	var out []string
	read := func(s string) float64 {
		n, _ := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), "_", ""), 64)
		return n
	}
	for _, m := range number10.FindAllString(code, -1) {
		out = append(out, plainNumber(read(m)))
	}
	for _, m := range amount.FindAllStringSubmatch(code, -1) {
		power := map[byte]float64{'k': 1 << 10, 'm': 1 << 20, 'g': 1 << 30}[strings.ToLower(m[2])[0]]
		out = append(out, plainNumber(read(m[1])*power))
	}
	for _, m := range product.FindAllString(code, -1) {
		n := 1.0
		for _, x := range strings.Split(m, "*") {
			n *= read(x)
		}
		out = append(out, plainNumber(n))
	}
	return out
}

// constantsOf are the numbers that the code gives to the constants named next to a line.
func constantsOf(near, code string) []string {
	var out []string
	for _, c := range constant.FindAllString(near, -1) {
		given := regexp.MustCompile(`\b` + c + `\b['"]?\s*(?:[:=,]|=>)\s*([^\n;]+)`)
		for _, m := range given.FindAllStringSubmatch(code, -1) {
			out = append(out, numbersOf(m[1])...)
		}
	}
	return out
}
