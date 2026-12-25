package geofabrik

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"math"
	"os"
	"sort"
	"testing"

	"github.com/qedus/osmpbf/OSMPBF"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// The pieces of a fixture extract, written as a real .osm.pbf: a header
// block, then one data block with the nodes, the ways and the relations,
// in that order, the way Geofabrik sorts its extracts.
type fixtureNode struct {
	ID       int64
	Lat, Lon float64
	Tags     map[string]string
}

type fixtureWay struct {
	ID    int64
	Nodes []int64
	Tags  map[string]string
}

type fixtureMember struct {
	WayID int64
	Role  string
}

type fixtureRelation struct {
	ID      int64
	Members []fixtureMember
	Tags    map[string]string
}

// writeExtract writes the fixture extract to path.
func writeExtract(t *testing.T, path string, nodes []fixtureNode, ways []fixtureWay, relations []fixtureRelation) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, extractBytes(t, nodes, ways, relations), 0o644))
}

func extractBytes(t *testing.T, nodes []fixtureNode, ways []fixtureWay, relations []fixtureRelation) []byte {
	t.Helper()
	var file bytes.Buffer

	header, err := proto.Marshal(&OSMPBF.HeaderBlock{RequiredFeatures: []string{"OsmSchema-V0.6", "DenseNodes"}})
	require.NoError(t, err)
	writeBlob(t, &file, "OSMHeader", header)

	strings := &stringTable{index: map[string]uint32{"": 0}, list: []string{""}}
	group := &OSMPBF.PrimitiveGroup{}
	for _, node := range nodes {
		keys, values := strings.tags(node.Tags)
		group.Nodes = append(group.Nodes, &OSMPBF.Node{
			Id:   proto.Int64(node.ID),
			Lat:  proto.Int64(int64(math.Round(node.Lat * 1e7))),
			Lon:  proto.Int64(int64(math.Round(node.Lon * 1e7))),
			Keys: keys, Vals: values,
		})
	}
	wayGroup := &OSMPBF.PrimitiveGroup{}
	for _, way := range ways {
		keys, values := strings.tags(way.Tags)
		var refs []int64
		previous := int64(0)
		for _, id := range way.Nodes {
			refs = append(refs, id-previous)
			previous = id
		}
		wayGroup.Ways = append(wayGroup.Ways, &OSMPBF.Way{Id: proto.Int64(way.ID), Keys: keys, Vals: values, Refs: refs})
	}
	relationGroup := &OSMPBF.PrimitiveGroup{}
	for _, relation := range relations {
		keys, values := strings.tags(relation.Tags)
		var roles []int32
		var ids []int64
		var types []OSMPBF.Relation_MemberType
		previous := int64(0)
		for _, member := range relation.Members {
			roles = append(roles, int32(strings.id(member.Role)))
			ids = append(ids, member.WayID-previous)
			previous = member.WayID
			types = append(types, OSMPBF.Relation_WAY)
		}
		relationGroup.Relations = append(relationGroup.Relations, &OSMPBF.Relation{
			Id: proto.Int64(relation.ID), Keys: keys, Vals: values, RolesSid: roles, Memids: ids, Types: types,
		})
	}

	block, err := proto.Marshal(&OSMPBF.PrimitiveBlock{
		Stringtable:    &OSMPBF.StringTable{S: strings.list},
		Primitivegroup: []*OSMPBF.PrimitiveGroup{group, wayGroup, relationGroup},
	})
	require.NoError(t, err)
	writeBlob(t, &file, "OSMData", block)
	return file.Bytes()
}

func writeBlob(t *testing.T, file *bytes.Buffer, kind string, data []byte) {
	t.Helper()
	var compressed bytes.Buffer
	writer := zlib.NewWriter(&compressed)
	_, err := writer.Write(data)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	blob, err := proto.Marshal(&OSMPBF.Blob{RawSize: proto.Int32(int32(len(data))), Data: &OSMPBF.Blob_ZlibData{ZlibData: compressed.Bytes()}})
	require.NoError(t, err)
	header, err := proto.Marshal(&OSMPBF.BlobHeader{Type: proto.String(kind), Datasize: proto.Int32(int32(len(blob)))})
	require.NoError(t, err)

	require.NoError(t, binary.Write(file, binary.BigEndian, uint32(len(header))))
	file.Write(header)
	file.Write(blob)
}

type stringTable struct {
	index map[string]uint32
	list  []string
}

func (s *stringTable) id(value string) uint32 {
	if id, ok := s.index[value]; ok {
		return id
	}
	id := uint32(len(s.list))
	s.index[value] = id
	s.list = append(s.list, value)
	return id
}

// tags is the string ids of tags, keys in order, so the fixture is the same
// on every run.
func (s *stringTable) tags(tags map[string]string) ([]uint32, []uint32) {
	names := make([]string, 0, len(tags))
	for name := range tags {
		names = append(names, name)
	}
	sort.Strings(names)
	var keys, values []uint32
	for _, name := range names {
		keys = append(keys, s.id(name))
		values = append(values, s.id(tags[name]))
	}
	return keys, values
}
