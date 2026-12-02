package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	byteKB int64 = 1 << 10
	byteMB int64 = 1 << 20
	byteGB int64 = 1 << 30
	byteTB int64 = 1 << 40
)

// MarshalYAML keeps byte sizes human readable when a config is written back.
func (b ByteSize) MarshalYAML() (any, error) { return b.String(), nil }

// UnmarshalYAML parses byte sizes such as 1024, 1.5MB or 100 GB.
func (b *ByteSize) UnmarshalYAML(node *yaml.Node) error {
	value, err := parseByteSize(node.Value)
	if err != nil {
		return fmt.Errorf("invalid byte size %q", node.Value)
	}
	*b = value
	return nil
}

// ParseByteSize parses user input using the same rules as the YAML loader.
func ParseByteSize(text string) (ByteSize, error) {
	value, err := parseByteSize(text)
	if err != nil {
		return 0, fmt.Errorf("invalid byte size %q", text)
	}
	return value, nil
}

func parseByteSize(text string) (ByteSize, error) {
	value := strings.ToUpper(strings.TrimSpace(text))
	multiplier := int64(1)
	for _, unit := range []struct {
		suffix string
		factor int64
	}{{"KB", byteKB}, {"MB", byteMB}, {"GB", byteGB}, {"TB", byteTB}} {
		if strings.HasSuffix(value, unit.suffix) {
			value = strings.TrimSpace(strings.TrimSuffix(value, unit.suffix))
			multiplier = unit.factor
			break
		}
	}
	number, err := strconv.ParseFloat(value, 64)
	bytes := number * float64(multiplier)
	if err != nil || number < 0 || math.IsNaN(bytes) || math.IsInf(bytes, 0) || bytes >= math.Exp2(63) {
		return 0, fmt.Errorf("invalid byte size %q", text)
	}
	return ByteSize(bytes), nil
}

// String renders a compact, parseable value such as "10MB" or "1.5GB".
func (b ByteSize) String() string {
	value := int64(b)
	if value == 0 {
		return "0"
	}
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	for _, unit := range []struct {
		name string
		size int64
	}{{"TB", byteTB}, {"GB", byteGB}, {"MB", byteMB}, {"KB", byteKB}} {
		if value < unit.size {
			continue
		}
		if value%unit.size == 0 {
			return sign + strconv.FormatInt(value/unit.size, 10) + unit.name
		}
		scaled := strconv.FormatFloat(float64(value)/float64(unit.size), 'f', 2, 64)
		scaled = strings.TrimRight(strings.TrimRight(scaled, "0"), ".")
		return sign + scaled + unit.name
	}
	return sign + strconv.FormatInt(value, 10)
}

// Human renders a display value with a space, e.g. "10 GB" or "512 B".
func (b ByteSize) Human() string {
	value := int64(b)
	if value > -1024 && value < 1024 {
		return strconv.FormatInt(value, 10) + " B"
	}
	text := b.String()
	index := strings.IndexFunc(text, func(r rune) bool { return r >= 'A' && r <= 'Z' })
	if index <= 0 {
		return text
	}
	return text[:index] + " " + text[index:]
}

// SplitByteSize splits a value into an editable number and unit pair.
func SplitByteSize(value int64) (amount float64, unit string) {
	if value == 0 {
		return 0, "MB"
	}
	for _, candidate := range []struct {
		name string
		size int64
	}{{"TB", byteTB}, {"GB", byteGB}, {"MB", byteMB}, {"KB", byteKB}} {
		if value >= candidate.size {
			return float64(value) / float64(candidate.size), candidate.name
		}
	}
	return float64(value), "B"
}

// JoinByteSize builds a value from a numeric amount and a unit.
func JoinByteSize(amount float64, unit string) (ByteSize, error) {
	if amount < 0 {
		return 0, fmt.Errorf("invalid byte size %q", strconv.FormatFloat(amount, 'f', -1, 64)+unit)
	}
	text := strconv.FormatFloat(amount, 'f', -1, 64)
	if unit != "" && unit != "B" {
		text += unit
	}
	return ParseByteSize(text)
}
