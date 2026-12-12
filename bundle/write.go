package bundle

import (
	"archive/zip"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Writer writes a bundle as it goes, so an export of any size is streamed: an object's
// records, then the next object's, then its files, and the manifest last, once every count
// is known. A zip's directory is at its end, so a reader finds the manifest wherever it is.
type Writer struct {
	z   *zip.Writer
	enc *json.Encoder
	at  time.Time
}

func NewWriter(w io.Writer, at time.Time) *Writer { return &Writer{z: zip.NewWriter(w), at: at} }

func (w *Writer) create(name string) (io.Writer, error) {
	return w.z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: w.at})
}

// Object starts an object's file of records; Line writes each.
func (w *Writer) Object(name string) error {
	f, err := w.create("objects/" + name + ".ndjson")
	w.enc = json.NewEncoder(f)
	w.enc.SetEscapeHTML(false)
	return err
}

func (w *Writer) Line(l Line) error { return w.enc.Encode(l) }

// Setup starts setup/<table>.ndjson; Row writes each of its rows.
func (w *Writer) Setup(table string) error {
	f, err := w.create("setup/" + table + ".ndjson")
	w.enc = json.NewEncoder(f)
	w.enc.SetEscapeHTML(false)
	return err
}

func (w *Writer) Row(row map[string]any) error { return w.enc.Encode(row) }

// File writes a file the bundle carries, at files/<name>.
func (w *Writer) File(name string, body io.Reader) error {
	f, err := w.create("files/" + name)
	if err == nil {
		_, err = io.Copy(f, body)
	}
	return err
}

// Close writes the manifest and ends the zip.
func (w *Writer) Close(m Manifest) error {
	m.Version = Version
	f, err := w.create("manifest.json")
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return err
	}
	return w.z.Close()
}

// CSVs writes a zip of CSV files, one an object, its first row the fields' names.
type CSVs struct {
	z   *zip.Writer
	csv *csv.Writer
	at  time.Time
}

func NewCSVs(w io.Writer, at time.Time) *CSVs { return &CSVs{z: zip.NewWriter(w), at: at} }

func (s *CSVs) Sheet(name string, headers []string) error {
	if s.csv != nil {
		s.csv.Flush()
		if err := s.csv.Error(); err != nil {
			return err
		}
	}
	f, err := s.z.CreateHeader(&zip.FileHeader{Name: name + ".csv", Method: zip.Deflate, Modified: s.at})
	if err != nil {
		return err
	}
	s.csv = csv.NewWriter(f)
	return s.csv.Write(headers)
}

// Row writes a row; a value that a spreadsheet would read as a formula is written as text.
func (s *CSVs) Row(cells []any) error {
	out := make([]string, len(cells))
	for i, c := range cells {
		if c == nil {
			continue
		}
		v := fmt.Sprint(c)
		if _, text := c.(string); text && v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
			v = "'" + v
		}
		out[i] = v
	}
	return s.csv.Write(out)
}

func (s *CSVs) Close() error {
	if s.csv != nil {
		s.csv.Flush()
		if err := s.csv.Error(); err != nil {
			return err
		}
	}
	return s.z.Close()
}
