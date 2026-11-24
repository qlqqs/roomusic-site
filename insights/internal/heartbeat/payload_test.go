package heartbeat

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readHeartbeatSample(t *testing.T, file string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "heartbeats", file))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDecodeHeartbeatSamples(t *testing.T) {
	for _, tc := range []struct {
		file   string
		schema int
	}{
		{"schema-1.json", 1},
		{"schema-2.json", 2},
		{"schema-3.json", 3},
	} {
		t.Run(tc.file, func(t *testing.T) {
			raw := readHeartbeatSample(t, tc.file)
			payload, err := Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			if payload.Schema != tc.schema {
				t.Fatalf("schema = %d，期望 %d", payload.Schema, tc.schema)
			}

			// 按结构体标签重新编码，核对所有层级的键和值，包括旧版本中省略的设备字段。
			encoded, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			var sample, roundTrip map[string]any
			if err := json.Unmarshal(raw, &sample); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(sample, roundTrip) {
				t.Errorf("样本与 Payload 编码的字段或值不一致：样本 %s，编码 %s", raw, encoded)
			}
		})
	}
}

func TestDecodeHeartbeatRejectsInvalidSchemaFields(t *testing.T) {
	for _, tc := range []struct {
		name, file, old, replacement string
	}{
		{"schema_1_with_airplay", "schema-1.json", `"upnp": "0"`, `"upnp": "0", "airplay": "1"`},
		{"schema_2_with_airplay", "schema-2.json", `"upnp": "0"`, `"upnp": "0", "airplay": "1"`},
		{"schema_1_with_cast", "schema-1.json", `"upnp": "0"`, `"upnp": "0", "cast": "0"`},
		{"schema_3_missing_airplay", "schema-3.json", `"airplay": "1",`, ""},
		{"schema_3_invalid_airplay", "schema-3.json", `"airplay": "1"`, `"airplay": "21+"`},
		{"schema_3_null_airplay", "schema-3.json", `"airplay": "1"`, `"airplay": null`},
		{"schema_4", "schema-3.json", `"schema": 3`, `"schema": 4`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sample := string(readHeartbeatSample(t, tc.file))
			body := strings.Replace(sample, tc.old, tc.replacement, 1)
			if body == sample {
				t.Fatal("测试没有改变输入")
			}
			if _, err := Decode(strings.NewReader(body)); err != ErrInvalid {
				t.Fatalf("解码错误 = %v，期望拒绝心跳", err)
			}
		})
	}
}

func TestInsightsStrictDecode(t *testing.T) {
	const valid = `{"schema":1,"instance_id":"a1000000-0000-4000-8000-000000000001","version":"1.2.3","os":"linux","arch":"arm64","container":false,"library":{"tracks":"0","releases":"1-999"},"members":"2-5","features":{"auto_curation":true,"steward_model":false,"mcp_token":false,"lan_devices":false,"dsp":true,"scheduled_scan":false,"plugins":"2-5"},"devices_30d":{"browser":"1","upnp":"0"}}`
	want := Payload{
		Schema: 1, InstanceID: "a1000000-0000-4000-8000-000000000001", Version: "1.2.3", OS: "linux", Arch: "arm64",
		Library: Library{Tracks: "0", Releases: "1-999"}, Members: "2-5",
		Features: Features{AutoCuration: true, DSP: true, Plugins: "2-5"}, Devices30d: Devices{Browser: "1", UPnP: "0"},
	}
	if got, err := Decode(strings.NewReader(valid + strings.Repeat(" ", 4096-len(valid)))); err != nil || got != want {
		t.Fatalf("4096 字节心跳解码 = %+v，错误 %v", got, err)
	}
	maxVersion := "1.2.3-" + strings.Repeat("a", 58)
	if got, err := Decode(strings.NewReader(strings.Replace(valid, want.Version, maxVersion, 1))); err != nil || got.Version != maxVersion {
		t.Fatalf("64 字节版本解码 = %q，错误 %v", got.Version, err)
	}
	for _, tc := range []struct {
		name, old, replacement string
	}{
		{"unknown_root", `"schema":1`, `"schema":1,"username":"synthetic"`},
		{"unknown_nested", `"upnp":"0"`, `"upnp":"0","unknown":"0"`},
		{"duplicate_key", `"tracks":"0"`, `"tracks":"0","tracks":"1-999"`},
		{"wrong_key_case", `"os":`, `"OS":`},
		{"missing", `"container":false,`, ""},
		{"null_bool", `"container":false`, `"container":null`},
		{"null_object", `{"tracks":"0","releases":"1-999"}`, "null"},
		{"wrong_type", `"browser":"1"`, `"browser":1`},
		{"schema_version", `"schema":1`, `"schema":2`},
		{"not_uuid", want.InstanceID, "a1000000-0000-4000-8000-00000000000z"},
		{"version_format", want.Version, "arbitrary-text"},
		{"version_length", want.Version, "1.2.3-" + strings.Repeat("a", 59)},
		{"os_enum", `"linux"`, `"windows"`},
		{"arch_enum", `"arm64"`, `"386"`},
		{"tracks_enum", `"tracks":"0"`, `"tracks":"1"`},
		{"releases_enum", `"releases":"1-999"`, `"releases":"1-1000"`},
		{"members_enum", `"members":"2-5"`, `"members":"0"`},
		{"plugins_enum", `"plugins":"2-5"`, `"plugins":"6-20"`},
		{"browser_enum", `"browser":"1"`, `"browser":"21+"`},
		{"upnp_enum", `"upnp":"0"`, `"upnp":"50k+"`},
		{"trailing_object", valid, valid + `{}`},
		{"over_4KiB", valid, valid + strings.Repeat(" ", 4097-len(valid))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(valid, tc.old, tc.replacement, 1)
			if body == valid {
				t.Fatal("测试没有改变输入")
			}
			if _, err := Decode(strings.NewReader(body)); err != ErrInvalid {
				t.Fatalf("解码错误 = %v，期望拒绝心跳", err)
			}
		})
	}
}
