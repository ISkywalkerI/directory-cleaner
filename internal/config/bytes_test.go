package config

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestByteSizeStringRoundTrip(t *testing.T) {
	cases := []struct {
		value  ByteSize
		want   string
		human  string
		amount float64
		unit   string
	}{
		{10 * ByteSize(byteMB), "10MB", "10 MB", 10, "MB"},
		{ByteSize(3 * byteGB / 2), "1.5GB", "1.5 GB", 1.5, "GB"},
		{ByteSize(1536), "1.5KB", "1.5 KB", 1.5, "KB"},
		{0, "0", "0 B", 0, "MB"},
		{ByteSize(512), "512", "512 B", 512, "B"},
	}
	for _, item := range cases {
		if got := item.value.String(); got != item.want {
			t.Fatalf("String(%d) = %q, want %q", int64(item.value), got, item.want)
		}
		if got := item.value.Human(); got != item.human {
			t.Fatalf("Human(%d) = %q, want %q", int64(item.value), got, item.human)
		}
		amount, unit := SplitByteSize(int64(item.value))
		if unit != item.unit || amount != item.amount {
			t.Fatalf("SplitByteSize(%d) = %v %s, want %v %s", int64(item.value), amount, unit, item.amount, item.unit)
		}
	}
}

func TestByteSizeMarshalYAMLKeepsHumanUnits(t *testing.T) {
	type wrapper struct {
		Trigger ByteSize  `yaml:"trigger_bytes"`
		LogMax  *ByteSize `yaml:"audit_log_max_bytes"`
	}
	max := ByteSize(10 * ByteSize(byteMB))
	data, err := yaml.Marshal(wrapper{Trigger: ByteSize(100 * ByteSize(byteGB)), LogMax: &max})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "trigger_bytes: 100GB") {
		t.Fatalf("expected human readable trigger size, got:\n%s", text)
	}
	if !strings.Contains(text, "audit_log_max_bytes: 10MB") {
		t.Fatalf("expected human readable log size, got:\n%s", text)
	}
	var decoded wrapper
	if err := yaml.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Trigger != ByteSize(100*ByteSize(byteGB)) || decoded.LogMax == nil || *decoded.LogMax != max {
		t.Fatalf("round trip mismatch: %+v", decoded)
	}
}

func TestParseByteSizeRejectsInvalid(t *testing.T) {
	for _, text := range []string{"-1", "abc", "1XB", "", "1KB2"} {
		if _, err := ParseByteSize(text); err == nil {
			t.Fatalf("expected %q to be rejected", text)
		}
	}
	if _, err := JoinByteSize(-1, "MB"); err == nil {
		t.Fatal("expected negative amount to be rejected")
	}
}

func TestCheckValue(t *testing.T) {
	cases := []struct {
		kind  FieldKind
		value string
		ok    bool
	}{
		{KindDuration, "5m", true},
		{KindDuration, "0s", true},
		{KindDuration, "-1s", false},
		{KindDuration, "five", false},
		{KindBytes, "1.5GB", true},
		{KindBytes, "-2GB", false},
		{KindInt, "4", true},
		{KindInt, "0", false},
		{KindInt, "2.5", false},
		{KindBool, "false", true},
		{KindBool, "maybe", false},
		{KindText, "", true},
	}
	for _, item := range cases {
		err := CheckValue(item.kind, item.value)
		if item.ok && err != nil {
			t.Fatalf("CheckValue(%s,%q) unexpected error: %v", item.kind, item.value, err)
		}
		if !item.ok && err == nil {
			t.Fatalf("CheckValue(%s,%q) expected error", item.kind, item.value)
		}
	}
}
