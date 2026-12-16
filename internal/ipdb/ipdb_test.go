package ipdb

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"
)

// standardFields matches the field list of metowolf/qqwry.ipdb (standard edition).
var standardFields = []string{
	"country_name",
	"region_name",
	"city_name",
	"district_name",
	"owner_domain",
	"isp_domain",
	"country_code",
	"continent_code",
}

type fixturePrefix struct {
	cidr   string
	values []string // tab-separated fields matching Meta.Fields
}

// trieNode is a mutable node used to build synthetic .ipdb fixtures.
type trieNode struct {
	left  *trieNode
	right *trieNode
	leaf  *int // index into data records (nil if internal or empty)
}

// buildIPDB encodes a set of CIDR prefixes and their field values into a
// valid .ipdb binary file. IPv4 prefixes are automatically placed under
// the ::ffff:0:0/96 subtree as required by the IPDB specification.
func buildIPDB(t *testing.T, ipVersion uint16, fields []string, langs map[string]int, entries []fixturePrefix) []byte {
	t.Helper()
	root := &trieNode{}

	// Encode each entry's data record.
	records := make([]string, len(entries))
	for i, e := range entries {
		records[i] = strings.Join(e.values, "\t")
		p := netip.MustParsePrefix(e.cidr)
		var bits []byte
		var bitLen int
		if p.Addr().Is4() {
			// Place IPv4 under ::ffff:0:0/96 (80 zero bits + 16 one bits + 32 IPv4 bits).
			var full [16]byte
			full[10] = 0xff
			full[11] = 0xff
			v4 := p.Addr().As4()
			copy(full[12:], v4[:])
			bits = full[:]
			bitLen = 96 + p.Bits()
		} else {
			v6 := p.Addr().As16()
			bits = v6[:]
			bitLen = p.Bits()
		}
		cur := root
		for b := 0; b < bitLen; b++ {
			bit := (bits[b>>3] >> (7 - (b & 7))) & 1
			if bit == 0 {
				if cur.left == nil {
					cur.left = &trieNode{}
				}
				cur = cur.left
			} else {
				if cur.right == nil {
					cur.right = &trieNode{}
				}
				cur = cur.right
			}
		}
		idx := i
		cur.leaf = &idx
	}

	// Flatten internal nodes in BFS/DFS order to assign integer IDs.
	var nodes []*trieNode
	nodeID := map[*trieNode]int{}
	var collect func(n *trieNode)
	collect = func(n *trieNode) {
		if n == nil || n.leaf != nil {
			return
		}
		nodeID[n] = len(nodes)
		nodes = append(nodes, n)
		collect(n.left)
		collect(n.right)
	}
	collect(root)
	if len(nodes) == 0 {
		// Ensure at least one node exists if root itself is a leaf.
		nodes = append(nodes, &trieNode{})
	}
	nodeCount := len(nodes)

	// Build data pool; offset 0 is reserved (empty sentinel corresponding to node == nodeCount).
	var pool bytes.Buffer
	pool.Write([]byte{0x00, 0x00})
	recOffsets := make([]int, len(records))
	for i, r := range records {
		recOffsets[i] = pool.Len()
		var sz [2]byte
		binary.BigEndian.PutUint16(sz[:], uint16(len(r)))
		pool.Write(sz[:])
		pool.WriteString(r)
	}

	// Encode node table.
	var body bytes.Buffer
	childVal := func(c *trieNode) uint32 {
		if c == nil {
			return uint32(nodeCount) // empty sentinel
		}
		if c.leaf != nil {
			return uint32(nodeCount + recOffsets[*c.leaf])
		}
		return uint32(nodeID[c])
	}
	for _, n := range nodes {
		var buf [8]byte
		binary.BigEndian.PutUint32(buf[0:4], childVal(n.left))
		binary.BigEndian.PutUint32(buf[4:8], childVal(n.right))
		body.Write(buf[:])
	}
	body.Write(pool.Bytes())

	meta := Meta{
		Build:     1700000000,
		IPVersion: ipVersion,
		Languages: langs,
		NodeCount: nodeCount,
		TotalSize: body.Len(),
		Fields:    fields,
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal meta: %v", err)
	}

	var out bytes.Buffer
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(metaBytes)))
	out.Write(lenBuf[:])
	out.Write(metaBytes)
	out.Write(body.Bytes())
	return out.Bytes()
}

func mustOpen(t *testing.T, data []byte) *DB {
	t.Helper()
	db, err := openBytes(data)
	if err != nil {
		t.Fatalf("openBytes: %v", err)
	}
	return db
}

func TestQueryIPv4AndIPv6(t *testing.T) {
	data := buildIPDB(t, ipVersionV4|ipVersionV6, standardFields, map[string]int{"CN": 0}, []fixturePrefix{
		{
			cidr:   "8.8.8.0/24",
			values: []string{"美国", "", "", "", "google.com", "谷歌", "US", "NA"},
		},
		{
			cidr:   "183.62.57.0/24",
			values: []string{"中国", "广东", "广州", "天河", "", "电信", "CN", "AP"},
		},
		{
			cidr:   "114.114.114.0/24",
			values: []string{"中国", "北京", "北京", "", "", "联通", "CN", "AP"},
		},
		{
			cidr:   "2400:3200::/32",
			values: []string{"中国", "浙江", "杭州", "", "aliyun.com", "阿里云", "CN", "AP"},
		},
		{
			cidr:   "2001:4860:4860::/48",
			values: []string{"美国", "", "", "", "google.com", "谷歌", "US", "NA"},
		},
	})
	db := mustOpen(t, data)
	if !db.IsIPv4() || !db.IsIPv6() {
		t.Fatalf("IsIPv4=%v IsIPv6=%v, want both true", db.IsIPv4(), db.IsIPv6())
	}

	tests := []struct {
		name        string
		ip          string
		wantLoc     string
		wantCountry string
		wantRegion  string
		wantCity    string
		wantISP     string
		wantCC      string
		wantMask    int
		wantErr     error
	}{
		{
			name:        "ipv4 google dns",
			ip:          "8.8.8.8",
			wantLoc:     "美国 谷歌",
			wantCountry: "美国",
			wantISP:     "谷歌",
			wantCC:      "US",
			wantMask:    24,
		},
		{
			name:        "ipv4 china city and district",
			ip:          "183.62.57.1",
			wantLoc:     "中国 广东 广州 天河 电信",
			wantCountry: "中国",
			wantRegion:  "广东",
			wantCity:    "广州",
			wantISP:     "电信",
			wantCC:      "CN",
			wantMask:    24,
		},
		{
			name:        "ipv4 municipality dedups region and city",
			ip:          "114.114.114.114",
			wantLoc:     "中国 北京 联通",
			wantCountry: "中国",
			wantRegion:  "北京",
			wantCity:    "北京",
			wantISP:     "联通",
			wantCC:      "CN",
			wantMask:    24,
		},
		{
			name:        "ipv4-mapped ipv6 normalized to ipv4",
			ip:          "::ffff:8.8.8.8",
			wantLoc:     "美国 谷歌",
			wantCountry: "美国",
			wantISP:     "谷歌",
			wantCC:      "US",
			wantMask:    24,
		},
		{
			name:        "ipv6 aliyun dns",
			ip:          "2400:3200::1",
			wantLoc:     "中国 浙江 杭州 阿里云",
			wantCountry: "中国",
			wantRegion:  "浙江",
			wantCity:    "杭州",
			wantISP:     "阿里云",
			wantCC:      "CN",
			wantMask:    32,
		},
		{
			name:        "ipv6 google dns",
			ip:          "2001:4860:4860::8888",
			wantLoc:     "美国 谷歌",
			wantCountry: "美国",
			wantISP:     "谷歌",
			wantCC:      "US",
			wantMask:    48,
		},
		{
			name:    "ipv4 not found",
			ip:      "1.1.1.1",
			wantErr: ErrNotFound,
		},
		{
			name:    "ipv6 not found",
			ip:      "2606:4700:4700::1111",
			wantErr: ErrNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, err := db.QueryStr(tc.ip)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("QueryStr(%q) error = %v, want %v", tc.ip, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("QueryStr(%q): %v", tc.ip, err)
			}
			if got := rec.Location(); got != tc.wantLoc {
				t.Errorf("Location() = %q, want %q", got, tc.wantLoc)
			}
			if rec.Country != tc.wantCountry {
				t.Errorf("Country = %q, want %q", rec.Country, tc.wantCountry)
			}
			if rec.Region != tc.wantRegion {
				t.Errorf("Region = %q, want %q", rec.Region, tc.wantRegion)
			}
			if rec.City != tc.wantCity {
				t.Errorf("City = %q, want %q", rec.City, tc.wantCity)
			}
			if rec.ISP != tc.wantISP {
				t.Errorf("ISP = %q, want %q", rec.ISP, tc.wantISP)
			}
			if rec.CountryCode != tc.wantCC {
				t.Errorf("CountryCode = %q, want %q", rec.CountryCode, tc.wantCC)
			}
			if rec.Bitmask != tc.wantMask {
				t.Errorf("Bitmask = %d, want %d", rec.Bitmask, tc.wantMask)
			}
		})
	}
}

func TestQueryIPv4OnlyDatabaseRejectsIPv6(t *testing.T) {
	data := buildIPDB(t, ipVersionV4, standardFields, map[string]int{"CN": 0}, []fixturePrefix{
		{cidr: "8.8.8.0/24", values: []string{"美国", "", "", "", "", "谷歌", "US", "NA"}},
	})
	db := mustOpen(t, data)
	if !db.IsIPv4() || db.IsIPv6() {
		t.Fatalf("IsIPv4=%v IsIPv6=%v, want true/false", db.IsIPv4(), db.IsIPv6())
	}
	if _, err := db.QueryStr("2001:4860:4860::8888"); err == nil {
		t.Fatal("expected error querying IPv6 on IPv4-only database")
	}
	if rec, err := db.QueryStr("8.8.8.8"); err != nil || rec.Location() != "美国 谷歌" {
		t.Fatalf("QueryStr(8.8.8.8) = %q, %v", rec.Location(), err)
	}
}

func TestQueryInvalidIP(t *testing.T) {
	data := buildIPDB(t, ipVersionV4|ipVersionV6, standardFields, map[string]int{"CN": 0}, []fixturePrefix{
		{cidr: "8.8.8.0/24", values: []string{"美国", "", "", "", "", "谷歌", "US", "NA"}},
	})
	db := mustOpen(t, data)
	for _, bad := range []string{"", "abc", "1.2.3", "1.2.3.4.5", "gggg::1"} {
		if _, err := db.QueryStr(bad); err == nil {
			t.Errorf("QueryStr(%q): expected error, got nil", bad)
		}
	}
}

func TestMultiLanguageSelection(t *testing.T) {
	fields := []string{"country_name", "region_name", "city_name"}
	data := buildIPDB(t, ipVersionV4, fields, map[string]int{"EN": 0, "CN": 3}, []fixturePrefix{
		{cidr: "8.8.8.0/24", values: []string{"United States", "", "", "美国", "", ""}},
	})
	db := mustOpen(t, data)
	rec, err := db.QueryStr("8.8.8.8")
	if err != nil {
		t.Fatalf("QueryStr: %v", err)
	}
	if rec.Country != "美国" {
		t.Errorf("Country = %q, want %q (CN preferred over EN)", rec.Country, "美国")
	}
}

func TestRawCZDBRecordNormalization(t *testing.T) {
	rawFields := []string{"country_name", "region_name", "city_name", "owner_domain", "isp_domain"}
	data := buildIPDB(t, ipVersionV4, rawFields, map[string]int{"CN": 0}, []fixturePrefix{
		{cidr: "119.29.29.0/24", values: []string{"中国–广东–广州", "腾讯云", "", "", ""}},
		{cidr: "183.62.57.0/24", values: []string{"中国–广东–深圳–南山", "电信", "", "", ""}},
	})
	db := mustOpen(t, data)

	rec, err := db.QueryStr("119.29.29.29")
	if err != nil {
		t.Fatalf("QueryStr(119.29.29.29): %v", err)
	}
	if rec.Country != "中国" || rec.Region != "广东" || rec.City != "广州" || rec.District != "" || rec.ISP != "腾讯云" {
		t.Errorf("got %+v, want Country=中国 Region=广东 City=广州 ISP=腾讯云", rec)
	}
	if got := rec.Location(); got != "中国 广东 广州 腾讯云" {
		t.Errorf("Location() = %q, want %q", got, "中国 广东 广州 腾讯云")
	}

	rec2, err := db.QueryStr("183.62.57.1")
	if err != nil {
		t.Fatalf("QueryStr(183.62.57.1): %v", err)
	}
	if rec2.Country != "中国" || rec2.Region != "广东" || rec2.City != "深圳" || rec2.District != "南山" || rec2.ISP != "电信" {
		t.Errorf("got %+v, want Country=中国 Region=广东 City=深圳 District=南山 ISP=电信", rec2)
	}
}

func TestOpenErrors(t *testing.T) {
	valid := buildIPDB(t, ipVersionV4, standardFields, map[string]int{"CN": 0}, []fixturePrefix{
		{cidr: "8.8.8.0/24", values: []string{"美国", "", "", "", "", "", "US", "NA"}},
	})
	truncated := valid[:len(valid)-1]

	badMetaLen := []byte{0x00, 0x01, 0x00, 0x00, '{', '}'}
	badJSON := []byte{0x00, 0x00, 0x00, 0x04, 'n', 'o', 'p', 'e'}

	tests := []struct {
		name string
		data []byte
	}{
		{"too short", []byte{1, 2, 3}},
		{"meta length out of range", badMetaLen},
		{"invalid json meta", badJSON},
		{"truncated body", truncated},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := openBytes(tc.data); err == nil {
				t.Errorf("openBytes(%s): expected error, got nil", tc.name)
			}
		})
	}
}
