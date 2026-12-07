//  Copyright (c) 2026 Couchbase, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// 		http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package geojson

import (
	"bytes"
	"reflect"
	"testing"

	index "github.com/blevesearch/bleve_index_api"
)

// TestMarshalExtractRoundTrip marshals every shape type and decodes it back
// through ExtractShapesFromBytes, verifying the type prefix dispatch.
func TestMarshalExtractRoundTrip(t *testing.T) {
	shapes := []index.GeoJSON{
		NewGeoJsonPoint([]float64{4.5, 22.5}),
		NewGeoJsonMultiPoint([][]float64{{1, 1}, {50, 50}}),
		NewGeoJsonLinestring([][]float64{{0, 0}, {10, 10}}),
		NewGeoJsonMultilinestring([][][]float64{{{0, 0}, {5, 5}}, {{50, 50}, {55, 55}}}),
		NewGeoJsonPolygon([][][]float64{testSquare(0, 10)}),
		NewGeoJsonMultiPolygon([][][][]float64{{testSquare(0, 10)}, {testSquare(40, 50)}}),
		NewGeoCircle([]float64{10, 10}, "100km"),
		NewGeoEnvelope([][]float64{{0, 20}, {20, 0}}),
	}

	for _, shape := range shapes {
		s, ok := shape.(s2Serializable)
		if !ok {
			t.Fatalf("%T does not implement s2Serializable", shape)
		}
		data, err := s.Marshal()
		if err != nil {
			t.Fatalf("%T: marshal failed: %v", shape, err)
		}

		var reader *bytes.Reader
		got, err := ExtractShapesFromBytes(data, &reader, nil)
		if err != nil {
			t.Fatalf("%T: extract failed: %v", shape, err)
		}
		if reflect.TypeOf(got) != reflect.TypeOf(shape) {
			t.Fatalf("expected %T after the round trip, got %T", shape, got)
		}

		// the decoded shape carries only s2 state; it must still intersect
		// the original shape it was derived from
		if ok, err := got.Intersects(shape); err != nil || !ok {
			t.Fatalf("%T: expected the decoded shape to intersect the "+
				"original, got %v %v", shape, ok, err)
		}
	}
}

func TestExtractShapesFromBytesUnknownPrefix(t *testing.T) {
	var reader *bytes.Reader
	if _, err := ExtractShapesFromBytes([]byte{0xFF, 0x01}, &reader, nil); err == nil {
		t.Fatal("expected an error for an unknown shape prefix")
	}
}

func TestParseGeoJSONShape(t *testing.T) {
	tests := []struct {
		input    string
		wantType string
	}{
		{`{"type": "point", "coordinates": [1, 1]}`, PointType},
		{`{"type": "MultiPoint", "coordinates": [[1, 1], [2, 2]]}`, MultiPointType},
		{`{"type": "LineString", "coordinates": [[0, 0], [1, 1]]}`, LineStringType},
		{`{"type": "multilinestring", "coordinates": [[[0, 0], [1, 1]]]}`, MultiLineStringType},
		{`{"type": "Polygon", "coordinates": [[[0, 0], [1, 0], [1, 1], [0, 1], [0, 0]]]}`, PolygonType},
		{`{"type": "MULTIPOLYGON", "coordinates": [[[[0, 0], [1, 0], [1, 1], [0, 1], [0, 0]]]]}`, MultiPolygonType},
		{`{"type": "circle", "coordinates": [1, 1], "radius": "10km"}`, CircleType},
		{`{"type": "envelope", "coordinates": [[0, 1], [1, 0]]}`, EnvelopeType},
		{`{"type": "geometrycollection", "geometries": [{"type": "point", "coordinates": [1, 1]}]}`, GeometryCollectionType},
	}

	for i, test := range tests {
		shape, err := ParseGeoJSONShape([]byte(test.input))
		if err != nil {
			t.Fatalf("case %d: unexpected error: %v", i, err)
		}
		if shape.Type() != test.wantType {
			t.Fatalf("case %d: expected type %q, got %q", i, test.wantType, shape.Type())
		}
	}

	if _, err := ParseGeoJSONShape([]byte(`{"type": "hexagon", "coordinates": []}`)); err == nil {
		t.Fatal("expected an error for an unknown shape type")
	}
}

// TestParseGeoJSONShapeValue pins the bytes Value() returns for parsed
// shapes, and that parsing them again yields the same bytes. The expected
// values were captured from the json-iterator implementation this package
// used before moving to encoding/json; the only cases that differ are noted.
func TestParseGeoJSONShapeValue(t *testing.T) {
	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{input: `{"type":"point","coordinates":[1.5,2.25]}`,
			want: `{"type":"point","coordinates":[1.5,2.25]}`},
		// json-iterator wrote these exponents as 1e-07 and -1e-09
		{input: `{"type":"Point","coordinates":[0.0000001,-1e-9]}`,
			want: `{"type":"Point","coordinates":[1e-7,-1e-9]}`},
		{input: `{"type":"point","coordinates":[1e21,123456789012345678901234]}`,
			want: `{"type":"point","coordinates":[1e+21,1.2345678901234569e+23]}`},
		{input: `{"type":"point","coordinates":[-0,0]}`,
			want: `{"type":"point","coordinates":[-0,0]}`},
		{input: `{"type":"multipoint","coordinates":[[1,2],[3.3333333333333335,4]]}`,
			want: `{"type":"multipoint","coordinates":[[1,2],[3.3333333333333335,4]]}`},
		{input: `{"type":"linestring","coordinates":[[1,2],[3,4]]}`,
			want: `{"type":"linestring","coordinates":[[1,2],[3,4]]}`},
		{input: `{"type":"multilinestring","coordinates":[[[1,2],[3,4]],[[5,6],[7,8]]]}`,
			want: `{"type":"multilinestring","coordinates":[[[1,2],[3,4]],[[5,6],[7,8]]]}`},
		{input: `{"type":"polygon","coordinates":[[[0,0],[10,0],[10,10],[0,10],[0,0]]]}`,
			want: `{"type":"polygon","coordinates":[[[0,0],[10,0],[10,10],[0,10],[0,0]]]}`},
		{input: `{"type":"multipolygon","coordinates":[[[[0,0],[10,0],[10,10],[0,10],[0,0]]],[[[20,20],[30,20],[30,30],[20,20]]]]}`,
			want: `{"type":"multipolygon","coordinates":[[[[0,0],[10,0],[10,10],[0,10],[0,0]]],[[[20,20],[30,20],[30,30],[20,20]]]]}`},
		{input: `{"type":"circle","coordinates":[1,2],"radius":"100m"}`,
			want: `{"type":"circle","coordinates":[1,2],"radius":"100m"}`},
		{input: `{"type":"envelope","coordinates":[[1,10],[10,1]]}`,
			want: `{"type":"envelope","coordinates":[[1,10],[10,1]]}`},
		{input: `{"type":"geometrycollection","geometries":[{"type":"point","coordinates":[1,2]},{"type":"linestring","coordinates":[[1,2],[3,4]]},{"type":"circle","coordinates":[1,2],"radius":"1km"}]}`,
			want: `{"type":"geometrycollection","geometries":[{"type":"point","coordinates":[1,2]},{"type":"linestring","coordinates":[[1,2],[3,4]]},{"type":"circle","coordinates":[1,2],"radius":"1km"}]}`},
		// unknown fields are dropped
		{input: `{"type":"point","coordinates":[1,2],"extra":{"a":[1,2,3]}}`,
			want: `{"type":"point","coordinates":[1,2]}`},
		// keys match case-insensitively and the type keeps its case
		{input: `{"TYPE":"POINT","Coordinates":[1,2]}`,
			want: `{"type":"POINT","coordinates":[1,2]}`},
		{input: `{"type":"point","coordinates":[null,2]}`,
			want: `{"type":"point","coordinates":[0,2]}`},
		{input: `{"type":"point","coordinates":[1,2,3]}`,
			want: `{"type":"point","coordinates":[1,2,3]}`},
		{input: `{"type":"point","coordinates":[1,2]}`,
			want: `{"type":"point","coordinates":[1,2]}`},

		{input: `{"type":"circle","coordinates":[1,2],"radius":"<&>"}`, wantErr: true},
		{input: `{"type":"point","coordinates":"bad"}`, wantErr: true},
		{input: `{"type":"point","coordinates":[1,2]`, wantErr: true},
		{input: `{"type":"polygon","coordinates":[[[0,0],[1,0]]],}`, wantErr: true},
		{input: `{"type":"point","coordinates":[1,2],"type":"linestring"}`, wantErr: true},
		{input: `{"type":"point","coordinates":[1,2]} trailing`, wantErr: true},
	}

	for i, test := range tests {
		shape, err := ParseGeoJSONShape([]byte(test.input))
		if test.wantErr {
			if err == nil {
				t.Errorf("case %d: expected an error for %s", i, test.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("case %d: unexpected error: %v", i, err)
			continue
		}
		got, err := shape.Value()
		if err != nil {
			t.Errorf("case %d: unexpected Value error: %v", i, err)
			continue
		}
		if string(got) != test.want {
			t.Errorf("case %d: expected %s, got %s", i, test.want, got)
			continue
		}

		reparsed, err := ParseGeoJSONShape(got)
		if err != nil {
			t.Errorf("case %d: reparse error: %v", i, err)
			continue
		}
		again, err := reparsed.Value()
		if err != nil {
			t.Errorf("case %d: unexpected Value error after reparse: %v", i, err)
			continue
		}
		if !bytes.Equal(again, got) {
			t.Errorf("case %d: round trip changed %s to %s", i, got, again)
		}
	}
}

func TestFilterGeoShapesOnRelation(t *testing.T) {
	// the document holds a point inside the query polygon
	docShape := NewGeoJsonPoint([]float64{5, 5}).(*Point)
	docBytes, err := docShape.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	queryShape := NewGeoJsonPolygon([][][]float64{testSquare(0, 10)})

	tests := []struct {
		relation string
		output   bool
	}{
		{"intersects", true},
		// the doc's point cannot contain the query polygon
		{"contains", false},
		// the query polygon contains the doc's point
		{"within", true},
		{"disjoint", false},
	}

	for _, test := range tests {
		var reader *bytes.Reader
		got, err := FilterGeoShapesOnRelation(queryShape, docBytes, test.relation, &reader, nil)
		if err != nil {
			t.Fatalf("relation %q: unexpected error: %v", test.relation, err)
		}
		if got != test.output {
			t.Fatalf("relation %q: expected %v, got %v", test.relation, test.output, got)
		}
	}

	var reader *bytes.Reader
	if _, err := FilterGeoShapesOnRelation(queryShape, docBytes, "overlapping", &reader, nil); err == nil {
		t.Fatal("expected an error for an unknown relation")
	}
}
