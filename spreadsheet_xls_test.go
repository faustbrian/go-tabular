package tabular

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	internalxls "github.com/faustbrian/go-tabular/v2/internal/xls"
)

func TestXLSReaderIngestsRealWorkbookFixture(t *testing.T) {
	t.Parallel()

	file, size := openSpreadsheetFixture(t, "testdata/spreadsheet/table.xls")
	closeTestResource(t, file)

	reader, err := OpenSpreadsheet(file, size, SpreadsheetConfig{
		Format: FormatXLS,
		Sheet:  "Table",
		Header: &HeaderConfig{
			Case:             HeaderCaseLower,
			RejectEmpty:      true,
			RejectDuplicates: true,
		},
	})
	if err != nil {
		t.Fatalf("OpenSpreadsheet() error = %v", err)
	}
	closeTestResource(t, reader)

	header, err := reader.Header()
	if err != nil {
		t.Fatalf("Header() error = %v", err)
	}
	if want := (Row{"code", "name", "description"}); !reflect.DeepEqual(header, want) {
		t.Fatalf("Header() = %#v, want %#v", header, want)
	}

	rows, err := readAllRows(reader)
	if err != nil {
		t.Fatalf("read rows: %v", err)
	}
	if len(rows) != 11 {
		t.Fatalf("row count = %d, want 11", len(rows))
	}
	if want := (Row{"code1", "name1", "description1"}); !reflect.DeepEqual(rows[0], want) {
		t.Fatalf("first row = %#v, want %#v", rows[0], want)
	}
	if want := (Row{"code11", "name11", "description11"}); !reflect.DeepEqual(rows[10], want) {
		t.Fatalf("last row = %#v, want %#v", rows[10], want)
	}

	if len(header) == 0 {
		t.Fatal("Header() returned no columns")
	}
	header[0] = "changed"
	headerAgain, err := reader.Header()
	if err != nil || len(headerAgain) == 0 || headerAgain[0] != "code" {
		t.Fatalf("second Header() = %#v, %v", headerAgain, err)
	}
}

func TestXLSReaderUsesFirstSheetWhenNameIsEmpty(t *testing.T) {
	t.Parallel()

	file, size := openSpreadsheetFixture(t, "testdata/spreadsheet/table.xls")
	closeTestResource(t, file)
	reader, err := OpenSpreadsheet(file, size, SpreadsheetConfig{Format: FormatXLS})
	if err != nil {
		t.Fatal(err)
	}
	closeTestResource(t, reader)
	row, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	if want := (Row{"Code", "Name", "Description"}); !reflect.DeepEqual(row, want) {
		t.Fatalf("Read() = %#v, want %#v", row, want)
	}
}

func TestXLSReaderPreservesStoredCellPresence(t *testing.T) {
	t.Parallel()

	file, size := openSpreadsheetFixture(t, "testdata/spreadsheet/table.xls")
	closeTestResource(t, file)
	reader, err := OpenSpreadsheet(file, size, SpreadsheetConfig{
		Format:               FormatXLS,
		PreserveCellPresence: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	closeTestResource(t, reader)
	row, err := reader.ReadCells()
	if err != nil {
		t.Fatal(err)
	}
	if len(row) != 3 {
		t.Fatalf("ReadCells() = %#v", row)
	}
	for index, cell := range row {
		if !cell.Present() || cell.Value() == "" {
			t.Fatalf("cell %d = %#v", index, cell)
		}
	}
}

func TestXLSReaderPadsEmptyRowsWithAbsentCells(t *testing.T) {
	t.Parallel()

	reader := newSpreadsheetReader(
		&xlsRowSource{
			rows: [][]internalxls.Cell{
				{{Value: "First"}, {Value: "Second"}},
				nil,
			},
			presence: [][]bool{{true, true}, nil},
		},
		SpreadsheetConfig{
			Format:               FormatXLS,
			Header:               &HeaderConfig{},
			PreserveCellPresence: true,
		},
	)
	row, err := reader.ReadCells()
	if err != nil {
		t.Fatal(err)
	}
	if len(row) != 2 ||
		row[0].Present() ||
		row[1].Present() ||
		row[0].Value() != "" ||
		row[1].Value() != "" {
		t.Fatalf("empty row = %#v", row)
	}
}

func TestXLSReaderReportsMissingSheetsAndBrokenWorkbooks(t *testing.T) {
	t.Parallel()

	file, size := openSpreadsheetFixture(t, "testdata/spreadsheet/table.xls")
	closeTestResource(t, file)
	_, err := OpenSpreadsheet(file, size, SpreadsheetConfig{Format: FormatXLS, Sheet: "Missing"})
	if !errors.Is(err, ErrorSpreadsheet) {
		t.Fatalf("missing sheet error = %v, want spreadsheet kind", err)
	}

	broken, brokenSize := openSpreadsheetFixture(t, "testdata/spreadsheet/malformed.xls")
	closeTestResource(t, broken)
	_, err = OpenSpreadsheet(broken, brokenSize, SpreadsheetConfig{Format: FormatXLS})
	if !errors.Is(err, ErrorSpreadsheet) {
		t.Fatalf("broken workbook error = %v, want spreadsheet kind", err)
	}
}

func TestXLSReaderEnforcesMaterializationLimit(t *testing.T) {
	t.Parallel()

	file, size := openSpreadsheetFixture(t, "testdata/spreadsheet/table.xls")
	closeTestResource(t, file)
	_, err := OpenSpreadsheet(file, size, SpreadsheetConfig{
		Format:           FormatXLS,
		MaxWorkbookBytes: size - 1,
	})
	if !errors.Is(err, ErrorLimitExceeded) {
		t.Fatalf("OpenSpreadsheet() error = %v, want limit-exceeded kind", err)
	}
}

func TestXLSReaderRefusesMissingPhysicalWorkbookSector(t *testing.T) {
	data, err := os.ReadFile("testdata/spreadsheet/table.xls")
	if err != nil {
		t.Fatal(err)
	}
	// Retain the real workbook prefix and declared stream size, but replace its
	// final sector with the first physically absent ID in the same FAT table.
	sectorSize := 1 << binary.LittleEndian.Uint16(data[30:32])
	fatSector := binary.LittleEndian.Uint32(data[76:80])
	fatOffset := (int(fatSector) + 1) * sectorSize
	physicalCount := len(data)/sectorSize - 1
	if sectorSize != 512 || physicalCount != 39 ||
		binary.LittleEndian.Uint32(data[fatOffset+33*4:fatOffset+34*4]) != 34 {
		t.Fatal("ordinary workbook fixture geometry changed")
	}
	binary.LittleEndian.PutUint32(data[fatOffset+33*4:fatOffset+34*4], uint32(physicalCount))
	binary.LittleEndian.PutUint32(data[fatOffset+physicalCount*4:fatOffset+(physicalCount+1)*4], 0xfffffffe)
	for _, presence := range []bool{false, true} {
		reader, openErr := OpenSpreadsheet(bytes.NewReader(data), int64(len(data)), SpreadsheetConfig{
			Format: FormatXLS, PreserveCellPresence: presence,
		})
		if reader != nil {
			closeTestResource(t, reader)
		}
		if reader != nil || !errors.Is(openErr, ErrorSpreadsheet) {
			t.Fatalf("missing physical sector admission (presence=%v): reader=%v, error=%v", presence, reader != nil, openErr)
		}
		var diagnostic *Error
		if !errors.As(openErr, &diagnostic) || diagnostic.Err == nil ||
			diagnostic.Err.Error() != "xls: sector outside file" ||
			strings.Contains(openErr.Error(), "sector outside file") {
			t.Fatalf("missing physical sector diagnostic (presence=%v): %v", presence, openErr)
		}
	}
}

func TestSpreadsheetValidatesCommonConfiguration(t *testing.T) {
	t.Parallel()

	valid := strings.NewReader("data")
	tests := []struct {
		name   string
		source io.ReaderAt
		size   int64
		config SpreadsheetConfig
	}{
		{name: "nil source", size: 0, config: SpreadsheetConfig{Format: FormatXLS}},
		{name: "negative size", source: valid, size: -1, config: SpreadsheetConfig{Format: FormatXLS}},
		{name: "unknown format", source: valid, size: 4, config: SpreadsheetConfig{Format: SpreadsheetFormat("ods")}},
		{name: "negative fields", source: valid, size: 4, config: SpreadsheetConfig{Format: FormatXLS, FieldsPerRecord: -1}},
		{name: "negative limit", source: valid, size: 4, config: SpreadsheetConfig{Format: FormatXLS, MaxWorkbookBytes: -1}},
		{name: "negative record limit", source: valid, size: 4, config: SpreadsheetConfig{Format: FormatXLS, MaxRecordBytes: -1}},
		{name: "negative field limit", source: valid, size: 4, config: SpreadsheetConfig{Format: FormatXLS, MaxFieldBytes: -1}},
		{name: "negative sheet limit", source: valid, size: 4, config: SpreadsheetConfig{Format: FormatXLS, MaxSheets: -1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := OpenSpreadsheet(test.source, test.size, test.config)
			if !errors.Is(err, ErrorInvalidConfig) {
				t.Fatalf("OpenSpreadsheet() error = %v, want invalid-config kind", err)
			}
		})
	}
}

func TestSpreadsheetReaderRejectsWrongRowShape(t *testing.T) {
	t.Parallel()

	file, size := openSpreadsheetFixture(t, "testdata/spreadsheet/table.xls")
	closeTestResource(t, file)
	reader, err := OpenSpreadsheet(file, size, SpreadsheetConfig{
		Format:          FormatXLS,
		FieldsPerRecord: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	closeTestResource(t, reader)
	_, err = reader.Read()
	if !errors.Is(err, ErrorMalformedRow) {
		t.Fatalf("Read() error = %v, want malformed-row kind", err)
	}
}

func TestSpreadsheetCloseIsIdempotent(t *testing.T) {
	t.Parallel()

	file, size := openSpreadsheetFixture(t, "testdata/spreadsheet/table.xls")
	closeTestResource(t, file)
	reader, err := OpenSpreadsheet(file, size, SpreadsheetConfig{Format: FormatXLS})
	if err != nil {
		t.Fatal(err)
	}
	if err = reader.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}
	if err = reader.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if _, err = reader.Read(); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Read() after close error = %v, want closed pipe", err)
	}
}

// FuzzOpenXLS seeds a real workbook and caps the source at 1 MiB while
// enabling cell presence. It traverses admitted rows to errors/EOF; ignored
// BIFF records are not turned into a full conformance oracle.
func FuzzOpenXLS(f *testing.F) {
	data, err := os.ReadFile("testdata/spreadsheet/table.xls")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Fuzz(func(_ *testing.T, data []byte) {
		reader, err := OpenSpreadsheet(bytes.NewReader(data), int64(len(data)), SpreadsheetConfig{
			Format:               FormatXLS,
			MaxWorkbookBytes:     1024 * 1024,
			PreserveCellPresence: true,
		})
		if err != nil {
			return
		}
		defer func() { _ = reader.Close() }()
		for {
			if _, err = reader.ReadCells(); err != nil {
				return
			}
		}
	})
}

// BenchmarkXLSReader materializes a small real workbook padded to 8 MiB,
// including per-operation byte-to-string copying and reader Close. Padding is
// input I/O size, not additional worksheet cells. Fixture/setup is not removed
// from timing by ResetTimer.
func BenchmarkXLSReader(b *testing.B) {
	data, err := os.ReadFile("testdata/spreadsheet/table.xls")
	if err != nil {
		b.Fatal(err)
	}
	data = append(data, make([]byte, 8*1024*1024-len(data))...)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for range b.N {
		reader, err := OpenSpreadsheet(strings.NewReader(string(data)), int64(len(data)), SpreadsheetConfig{Format: FormatXLS})
		if err != nil {
			b.Fatal(err)
		}
		if err = consumeRows(reader); err != nil {
			b.Fatal(err)
		}
		if err = reader.Close(); err != nil {
			b.Fatal(err)
		}
	}
}

func openSpreadsheetFixture(t *testing.T, name string) (*os.File, int64) {
	t.Helper()
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	return file, info.Size()
}
