// Package ipdb reads IPIP.net .ipdb IP geolocation database files
// (such as https://github.com/metowolf/qqwry.ipdb).
//
// Binary layout:
//
//   - Bytes [0:4]: big-endian uint32 metadata length (metaLen).
//   - Bytes [4:4+metaLen]: UTF-8 JSON metadata describing ip_version
//     (0x01 = IPv4, 0x02 = IPv6), languages, fields, node_count, and
//     total_size.
//   - Bytes [4+metaLen:]: body of length total_size, consisting of a
//     binary radix tree (node_count nodes of 8 bytes each: 4-byte
//     big-endian left child and 4-byte big-endian right child) followed
//     by the UTF-8 data pool.
//
// In the radix tree, a node value < node_count is an internal node
// index, node_count is the empty/not-found sentinel, and a value
// > node_count points into the data pool at byte offset
// (node - node_count + node_count*8). Each data entry is a 2-byte
// big-endian length prefix followed by tab-separated UTF-8 field
// values. IPv4 addresses sit under the ::ffff:0:0/96 prefix.
package ipdb

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"
)

const (
	ipVersionV4 = 0x01
	ipVersionV6 = 0x02
)

// ErrNotFound reports that an IP has no matching record in the database.
var ErrNotFound = errors.New("ip not found in database")

// Meta holds the JSON header of an .ipdb file.
type Meta struct {
	Build     int64          `json:"build"`
	IPVersion uint16         `json:"ip_version"`
	Languages map[string]int `json:"languages"`
	NodeCount int            `json:"node_count"`
	TotalSize int            `json:"total_size"`
	Fields    []string       `json:"fields"`
}

// DB is a loaded .ipdb database.
type DB struct {
	meta     Meta
	body     []byte
	v4offset int
	langOff  int
}

// Record is the structured geolocation result for one IPv4 or IPv6 address.
type Record struct {
	Country       string
	Region        string
	City          string
	District      string
	ISP           string
	OwnerDomain   string
	CountryCode   string
	ContinentCode string
	Bitmask       int
}

// Location joins the human-readable geographic and ISP fields, dropping
// empty parts and consecutive duplicates (such as municipalities where
// Region and City are identical).
func (r Record) Location() string {
	candidates := []string{r.Country, r.Region, r.City, r.District, r.ISP}
	parts := make([]string, 0, len(candidates))
	for _, p := range candidates {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(parts) > 0 && parts[len(parts)-1] == p {
			continue
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " ")
}

// Open reads an .ipdb file and returns a queryable database.
func Open(path string) (*DB, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return openBytes(data)
}

func openBytes(data []byte) (*DB, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("file too short to be an ipdb file (%d bytes)", len(data))
	}
	metaLen := int(binary.BigEndian.Uint32(data[0:4]))
	if metaLen <= 0 || 4+metaLen > len(data) {
		return nil, fmt.Errorf("invalid ipdb metadata length (%d)", metaLen)
	}
	var meta Meta
	if err := json.Unmarshal(data[4:4+metaLen], &meta); err != nil {
		return nil, fmt.Errorf("invalid ipdb metadata: %w", err)
	}
	if len(meta.Languages) == 0 || len(meta.Fields) == 0 {
		return nil, fmt.Errorf("ipdb metadata missing languages or fields")
	}
	if meta.NodeCount <= 0 {
		return nil, fmt.Errorf("ipdb has invalid node_count (%d)", meta.NodeCount)
	}
	if meta.TotalSize <= 0 || 4+metaLen+meta.TotalSize != len(data) {
		return nil, fmt.Errorf("ipdb file size mismatch (header declares %d bytes, got %d)", 4+metaLen+meta.TotalSize, len(data))
	}
	body := data[4+metaLen:]
	if meta.NodeCount*8 > len(body) {
		return nil, fmt.Errorf("ipdb node table (%d bytes) exceeds body (%d bytes)", meta.NodeCount*8, len(body))
	}

	db := &DB{
		meta:    meta,
		body:    body,
		langOff: pickLanguageOffset(meta.Languages),
	}
	if db.IsIPv4() {
		node := 0
		for i := 0; i < 96 && node < meta.NodeCount; i++ {
			if i >= 80 {
				node = db.readNode(node, 1)
			} else {
				node = db.readNode(node, 0)
			}
		}
		db.v4offset = node
	}
	return db, nil
}

// pickLanguageOffset selects CN if available, then EN, otherwise the
// language with the lowest column offset.
func pickLanguageOffset(langs map[string]int) int {
	if off, ok := langs["CN"]; ok {
		return off
	}
	if off, ok := langs["EN"]; ok {
		return off
	}
	best := -1
	for _, off := range langs {
		if best < 0 || off < best {
			best = off
		}
	}
	if best < 0 {
		return 0
	}
	return best
}

// Meta returns a copy of the database metadata header.
func (db *DB) Meta() Meta {
	return db.meta
}

// IsIPv4 reports whether the database supports IPv4 lookups.
func (db *DB) IsIPv4() bool {
	return (db.meta.IPVersion & ipVersionV4) == ipVersionV4
}

// IsIPv6 reports whether the database supports IPv6 lookups.
func (db *DB) IsIPv6() bool {
	return (db.meta.IPVersion & ipVersionV6) == ipVersionV6
}

// QueryStr parses s as an IPv4 or IPv6 address and queries the database.
func (db *DB) QueryStr(s string) (Record, error) {
	ip, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return Record{}, fmt.Errorf("invalid ip address %q", s)
	}
	return db.Query(ip)
}

// Query returns the record covering ip, or ErrNotFound if no record matches.
// IPv4-mapped IPv6 addresses (::ffff:a.b.c.d) are normalized to IPv4.
func (db *DB) Query(ip netip.Addr) (Record, error) {
	if !ip.IsValid() {
		return Record{}, fmt.Errorf("invalid ip address")
	}
	ip = ip.Unmap()

	var (
		raw      []byte
		node     int
		bitCount int
	)
	if ip.Is4() {
		if !db.IsIPv4() {
			return Record{}, fmt.Errorf("database does not support IPv4")
		}
		b := ip.As4()
		raw = b[:]
		node = db.v4offset
		bitCount = 32
	} else {
		if !db.IsIPv6() {
			return Record{}, fmt.Errorf("database does not support IPv6")
		}
		b := ip.As16()
		raw = b[:]
		node = 0
		bitCount = 128
	}

	var bitmask int
	for i := 0; i < bitCount; i++ {
		if node >= db.meta.NodeCount {
			bitmask = i
			break
		}
		bit := int((raw[i>>3] >> (7 - (i & 7))) & 1)
		node = db.readNode(node, bit)
		bitmask = i + 1
	}
	if node <= db.meta.NodeCount {
		return Record{}, ErrNotFound
	}

	rawFields, err := db.resolve(node)
	if err != nil {
		return Record{}, err
	}
	return db.parseRecord(rawFields, bitmask), nil
}

func (db *DB) readNode(node, idx int) int {
	off := node*8 + idx*4
	return int(binary.BigEndian.Uint32(db.body[off : off+4]))
}

func (db *DB) resolve(node int) ([]string, error) {
	dataStart := db.meta.NodeCount * 8
	resolved := node - db.meta.NodeCount + dataStart
	if resolved < dataStart || resolved+2 > len(db.body) {
		return nil, fmt.Errorf("ipdb data offset %d out of bounds", resolved)
	}
	size := int(binary.BigEndian.Uint16(db.body[resolved : resolved+2]))
	if resolved+2+size > len(db.body) {
		return nil, fmt.Errorf("ipdb record at offset %d truncated", resolved)
	}
	raw := string(db.body[resolved+2 : resolved+2+size])
	parts := strings.Split(raw, "\t")
	need := db.langOff + len(db.meta.Fields)
	if need > len(parts) {
		// Pad short records rather than panicking on malformed rows.
		padded := make([]string, need)
		copy(padded, parts)
		parts = padded
	}
	return parts[db.langOff:need], nil
}

func (db *DB) parseRecord(values []string, bitmask int) Record {
	rec := Record{Bitmask: bitmask}
	for i, name := range db.meta.Fields {
		if i >= len(values) {
			break
		}
		val := strings.TrimSpace(values[i])
		switch name {
		case "country_name":
			rec.Country = val
		case "region_name":
			rec.Region = val
		case "city_name":
			rec.City = val
		case "district_name":
			rec.District = val
		case "isp_domain":
			rec.ISP = val
		case "owner_domain":
			rec.OwnerDomain = val
		case "country_code":
			rec.CountryCode = val
		case "continent_code":
			rec.ContinentCode = val
		}
	}
	// Fallback normalization for raw CZDB-style .ipdb files (e.g. qqwry.raw.ipdb)
	// that pack "Country–Region–City–District" into country_name and ISP into
	// region_name while leaving city/district/isp empty.
	if rec.City == "" && rec.District == "" && rec.ISP == "" && strings.Contains(rec.Country, "–") {
		rawISP := rec.Region
		parts := strings.Split(rec.Country, "–")
		rec.Country = strings.TrimSpace(parts[0])
		rec.Region = ""
		if len(parts) >= 2 {
			rec.Region = strings.TrimSpace(parts[1])
		}
		if len(parts) >= 3 {
			rec.City = strings.TrimSpace(parts[2])
		}
		if len(parts) >= 4 {
			rec.District = strings.TrimSpace(parts[3])
		}
		rec.ISP = rawISP
	}
	return rec
}
