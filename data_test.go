//  Copyright (c) 2020 The Bluge Authors.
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

package segment

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type dataTest struct {
	name       string
	input      []byte
	sliceStart int
	sliceEnd   int
}

func TestData(t *testing.T) {
	const (
		kila = "kila"
		mega = "mega"
	)

	testCases := []dataTest{
		{
			name:  "simple",
			input: []byte("simple"),
		},
		{
			name:  kila,
			input: make([]byte, 1024),
		},
		{
			name:  mega,
			input: bytes.Repeat([]byte{'m'}, 1024*1024),
		},
		{
			name:     "simple-sliced",
			input:    []byte("simple"),
			sliceEnd: 4,
		},
		{
			name:       kila,
			input:      make([]byte, 1024),
			sliceStart: 4,
			sliceEnd:   1024 - 24,
		},
		{
			name:       mega,
			input:      bytes.Repeat([]byte{'m'}, 1024*1024),
			sliceStart: 27,
			sliceEnd:   (1024 * 1024) - 48,
		},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			testDataMem(t, testCase)
		})
	}

	tmpDir := t.TempDir()

	// repeat using files
	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name+"-file", func(t *testing.T) {
			testDataFile(t, tmpDir, testCase)
		})
	}
}

func testDataFile(t *testing.T, tmpDir string, testCase dataTest) {
	filePath := filepath.Join(tmpDir, testCase.name)

	err := os.WriteFile(filePath, testCase.input, 0600)
	if err != nil {
		t.Fatalf("error creating tmp file: %v", err)
	}

	f, err := os.Open(filePath)
	if err != nil {
		t.Fatalf("error opening tmp file: %v", err)
	}
	cleanup := func() {
		_ = f.Close()
	}
	data, err := NewDataFile(f)
	if err != nil {
		cleanup()
		t.Fatalf("error creating data file: %v", err)
	}
	var buf bytes.Buffer
	n, err := data.WriteTo(&buf)
	if err != nil {
		t.Errorf("error writing data: %v", err)
	}
	if n != int64(len(testCase.input)) {
		t.Errorf("write %d bytes, expected: %d", n, len(testCase.input))
	}
	if !bytes.Equal(buf.Bytes(), testCase.input) {
		t.Error("written data does not match input")
	}
	err = f.Close()
	if err != nil {
		t.Errorf("error closing tmp file: %v", err)
	}
}

func testDataMem(t *testing.T, testCase dataTest) {
	data := NewDataBytes(testCase.input)
	if testCase.sliceStart != 0 || testCase.sliceEnd != 0 {
		data = data.Slice(testCase.sliceStart, testCase.sliceEnd)
	}
	var buf bytes.Buffer
	n, err := data.WriteTo(&buf)
	if err != nil {
		t.Errorf("error writing data: %v", err)
	}
	expect := testCase.input
	if testCase.sliceStart != 0 || testCase.sliceEnd != 0 {
		expect = expect[testCase.sliceStart:testCase.sliceEnd]
	}
	if n != int64(len(expect)) {
		t.Errorf("write %d bytes, expected: %d", n, len(expect))
	}
	if !bytes.Equal(buf.Bytes(), expect) {
		t.Errorf("expected %v, got %v", expect, buf.Bytes())
	}
}

type errReaderAt struct{ err error }

func (e errReaderAt) ReadAt([]byte, int64) (int, error) { return 0, e.err }

func TestDataMemAccessors(t *testing.T) {
	input := make([]byte, 6, 10)
	copy(input, "simple")
	data := NewDataBytes(input)

	if got := data.Len(); got != 6 {
		t.Errorf("Len() = %d, expected 6", got)
	}
	if got := data.Size(); got != 10 {
		t.Errorf("Size() = %d, expected 10", got)
	}
	got, err := data.Read(1, 4)
	if err != nil {
		t.Fatalf("Read() error: %v", err)
	}
	if string(got) != "imp" {
		t.Errorf("Read() = %q, expected %q", got, "imp")
	}

	sliced := data.Slice(2, 5)
	if sliced.Len() != 3 {
		t.Errorf("sliced Len() = %d, expected 3", sliced.Len())
	}
	got, err = sliced.Read(0, 3)
	if err != nil {
		t.Fatalf("sliced Read() error: %v", err)
	}
	if string(got) != "mpl" {
		t.Errorf("sliced Read() = %q, expected %q", got, "mpl")
	}
}

func TestDataReader(t *testing.T) {
	data := NewDataBytes([]byte("simple"))
	r := data.Reader()
	buf := make([]byte, 4)

	steps := []struct {
		n    int
		want string
		err  error
	}{
		{n: 4, want: "simp"},
		{n: 2, want: "le"},
		{n: 0, err: io.EOF},
	}
	for i, step := range steps {
		n, err := r.Read(buf)
		if err != step.err {
			t.Fatalf("step %d: err = %v, expected %v", i, err, step.err)
		}
		if n != step.n || string(buf[:n]) != step.want {
			t.Fatalf("step %d: got %d %q, expected %d %q", i, n, buf[:n], step.n, step.want)
		}
	}
}

func TestDataReaderError(t *testing.T) {
	wantErr := errors.New("read failed")
	data := &Data{r: errReaderAt{err: wantErr}, sz: 4}

	if _, err := data.Read(0, 2); err != wantErr {
		t.Errorf("Data.Read() err = %v, expected %v", err, wantErr)
	}
	n, err := data.Reader().Read(make([]byte, 2))
	if err != wantErr || n != 0 {
		t.Errorf("DataReader.Read() = %d, %v, expected 0, %v", n, err, wantErr)
	}
	var buf bytes.Buffer
	if _, err := data.WriteTo(&buf); err != wantErr {
		t.Errorf("WriteTo() err = %v, expected %v", err, wantErr)
	}
}

func TestDataFileAccessors(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "data")
	input := []byte("hello world")
	if err := os.WriteFile(filePath, input, 0600); err != nil {
		t.Fatalf("error creating tmp file: %v", err)
	}
	f, err := os.Open(filePath)
	if err != nil {
		t.Fatalf("error opening tmp file: %v", err)
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			t.Errorf("error closing tmp file: %v", closeErr)
		}
	}()

	data, err := NewDataFile(f)
	if err != nil {
		t.Fatalf("error creating data file: %v", err)
	}
	if got := data.Len(); got != len(input) {
		t.Errorf("Len() = %d, expected %d", got, len(input))
	}
	if got := data.Size(); got != 0 {
		t.Errorf("Size() = %d, expected 0", got)
	}
	got, err := data.Read(6, 11)
	if err != nil {
		t.Fatalf("Read() error: %v", err)
	}
	if string(got) != "world" {
		t.Errorf("Read() = %q, expected %q", got, "world")
	}
	if _, err := data.Read(6, 20); err != io.EOF {
		t.Errorf("Read() past end err = %v, expected %v", err, io.EOF)
	}

	t.Run("slice", func(t *testing.T) {
		sliced := data.Slice(2, 9)
		if sliced.Len() != 7 {
			t.Errorf("sliced Len() = %d, expected 7", sliced.Len())
		}
		var buf bytes.Buffer
		n, err := sliced.WriteTo(&buf)
		if err != nil {
			t.Fatalf("sliced WriteTo() error: %v", err)
		}
		if n != 7 || buf.String() != "llo wor" {
			t.Errorf("sliced WriteTo() = %d %q, expected 7 %q", n, buf.String(), "llo wor")
		}
	})
}

func TestNewDataFileStatError(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "closed"))
	if err != nil {
		t.Fatalf("error creating tmp file: %v", err)
	}
	if err = f.Close(); err != nil {
		t.Fatalf("error closing tmp file: %v", err)
	}
	data, err := NewDataFile(f)
	if err == nil {
		t.Fatal("expected error for closed file")
	}
	if data != nil {
		t.Errorf("expected nil data, got %v", data)
	}
}
