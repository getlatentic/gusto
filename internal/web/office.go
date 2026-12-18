package web

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What a Word, PowerPoint or Excel file says, read from the text in the file's own XML. It is a reading of the words, not a drawing of the
// document: the page says so, and offers the file itself.

const (
	// mostPartRead is the most that is read of one part of such a file, which is a zip and can be made to be a great deal larger than it is.
	mostPartRead = 8 << 20
	// mostOfficeRead is the most that is read of all the parts of one file together.
	mostOfficeRead = 16 << 20
	mostParts      = 600
	mostRows       = 200
	mostColumns    = 26
	// mostOfficeText is how many bytes of words a page is given of one file, as a text file is cut at mostShown.
	mostOfficeText = 2 * mostShown
)

// officePart is one stretch of what a file says: a slide, a sheet, or the body of a document.
type officePart struct {
	Title string
	Lines []officeLine
	Rows  [][]string
	// Cut says some of the part's words were left out, to keep what a page is given to what it draws.
	Cut bool
}

// officeLine is one paragraph, with the style it was written in when that says it is a heading.
type officeLine struct {
	Text    string
	Heading int
}

// archiveOf is a regular file read as a zip of few enough entries, whose directory is read only once it says so.
func archiveOf(file *os.File) (*zip.Reader, bool) {
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !fewEntries(file, info.Size(), mostParts) {
		return nil, false
	}
	archive, err := zip.NewReader(file, info.Size())
	return archive, err == nil && len(archive.File) <= mostParts
}

// readOffice reads a .docx, .pptx or .xlsx. It says nothing for a file it cannot read as one.
func readOffice(path, ext string) ([]officePart, bool) {
	file, err := openInside(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	archive, ok := archiveOf(file)
	if !ok {
		return nil, false
	}
	left, cut := int64(mostOfficeRead), false
	parts := map[string]partFile{}
	for _, file := range archive.File {
		parts[file.Name] = partFile{File: file, left: &left, cut: &cut}
	}
	var read []officePart
	var fine bool
	switch ext {
	case ".docx":
		read, fine = docxParts(parts)
	case ".pptx":
		read, fine = pptxParts(parts)
	case ".xlsx":
		read, fine = xlsxParts(parts)
	default:
		return nil, false
	}
	if cut && len(read) > 0 {
		read[len(read)-1].Cut = true
	}
	return withinOfficeText(read, fine)
}

// withinOfficeText keeps the paragraphs and rows of the parts until what the page is given reaches mostOfficeText, and drops the rest.
// When the very first one is larger than the page is given, its start is kept, as a text file's is.
func withinOfficeText(parts []officePart, ok bool) ([]officePart, bool) {
	left, kept := mostOfficeText, false
	for i := range parts {
		for at, line := range parts[i].Lines {
			if left -= len(line.Text) + officeLineCost; left < 0 {
				parts[i].Lines, parts[i].Cut, parts = parts[i].Lines[:at], true, parts[:i+1]
				if !kept {
					parts[i].Lines = []officeLine{{Text: startOf(line.Text, left+len(line.Text)), Heading: line.Heading}}
				}
				return parts, ok
			}
			kept = true
		}
		for at, row := range parts[i].Rows {
			before := left
			for _, cell := range row {
				left -= len(cell) + officeLineCost
			}
			if left < 0 {
				parts[i].Rows, parts[i].Cut, parts = parts[i].Rows[:at], true, parts[:i+1]
				if !kept {
					parts[i].Rows = [][]string{startOfRow(row, before)}
				}
				return parts, ok
			}
			kept = true
		}
	}
	return parts, ok
}

// startOf is the first most bytes of text, ended at a whole character.
func startOf(text string, most int) string {
	if most >= len(text) {
		return text
	}
	most = max(most, 0)
	for most > 0 && !utf8.RuneStart(text[most]) {
		most--
	}
	return text[:most]
}

// startOfRow is the cells of a row that fit in the room, the last of them cut at what is left.
func startOfRow(row []string, room int) []string {
	var kept []string
	for _, cell := range row {
		if room -= officeLineCost; room <= 0 {
			break
		}
		cell = startOf(cell, room)
		kept, room = append(kept, cell), room-len(cell)
	}
	return kept
}

// officeLineCost is what a paragraph or a cell costs of the page beyond its words.
const officeLineCost = 32

func partReader(file partFile) io.ReadCloser {
	if file.File == nil {
		return nil
	}
	if *file.left <= 0 {
		*file.cut = true
		return nil
	}
	opened, err := file.File.Open()
	if err != nil {
		return nil
	}
	reader := &countedReader{reader: opened, limit: min(mostPartRead, *file.left), left: file.left, cut: file.cut}
	return struct {
		io.Reader
		io.Closer
	}{reader, opened}
}

// partFile is a part of a document with how many more bytes may be read, across all of the document's parts, and whether any
// of the document was left unread.
type partFile struct {
	File *zip.File
	left *int64
	cut  *bool
}

// noteCut notes that some of the document was not read.
func (f partFile) noteCut() { *f.cut = true }

// countedReader reads up to its limit of a part, takes what it reads from the bytes left to read of a document, and notes when the
// part had more.
type countedReader struct {
	reader io.Reader
	limit  int64
	left   *int64
	cut    *bool
}

func (c *countedReader) Read(p []byte) (int, error) {
	if c.limit <= 0 {
		var one [1]byte
		if n, _ := c.reader.Read(one[:]); n > 0 {
			*c.cut = true
		}
		return 0, io.EOF
	}
	if int64(len(p)) > c.limit {
		p = p[:c.limit]
	}
	n, err := c.reader.Read(p)
	c.limit -= int64(n)
	*c.left -= int64(n)
	return n, err
}

var headingStyle = regexp.MustCompile(`(?i)^(title|heading\s*([1-6]))$`)

// docxParts is the paragraphs of a document, in order, with the ones styled as headings marked.
func docxParts(parts map[string]partFile) ([]officePart, bool) {
	reader := partReader(parts["word/document.xml"])
	if reader == nil {
		return nil, false
	}
	defer reader.Close()
	var doc docxReader
	decoder := newWalk(reader)
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			doc.start(element)
		case xml.CharData:
			if doc.inText && doc.skipping == 0 && len(doc.open) > 0 {
				doc.top().text.Write(element)
			}
		case xml.EndElement:
			doc.end(element.Name.Local)
		}
	}
	return []officePart{{Lines: doc.lines, Cut: decoder.unfinished()}}, len(doc.lines) > 0
}

// docxReader is where the reading of a document is: the lines so far, the paragraphs still open, and whether it is in words.
type docxReader struct {
	lines    []officeLine
	open     []*paragraph
	inText   bool
	inChange bool
	// skipping is how many fallbacks it is in: a text box is written twice, and the copy for readers that do not know it is left out.
	skipping int
}

func (d *docxReader) top() *paragraph { return d.open[len(d.open)-1] }

func (d *docxReader) start(element xml.StartElement) {
	if d.skips(element.Name.Local, 1) {
		return
	}
	switch element.Name.Local {
	case "p":
		d.open = append(d.open, &paragraph{})
	case "pPrChange":
		d.inChange = true
	case "pStyle":
		// Inside a tracked change the style is the one the paragraph had before, not the one it has.
		if len(d.open) > 0 && !d.inChange {
			d.top().styled(element)
		}
	case "t":
		d.inText = true
	case "tab":
		d.write("\t")
	case "br":
		d.write("\n")
	}
}

// skips says whether an element that is entered (1) or left (-1) is in a fallback, or is the fallback itself.
func (d *docxReader) skips(name string, step int) bool {
	if name == "Fallback" {
		d.skipping += step
	}
	return d.skipping > 0
}

func (d *docxReader) write(text string) {
	if len(d.open) > 0 {
		d.top().text.WriteString(text)
	}
}

func (d *docxReader) end(name string) {
	if d.skips(name, -1) {
		return
	}
	switch name {
	case "t":
		d.inText = false
	case "pPrChange":
		d.inChange = false
	case "p":
		if len(d.open) > 0 {
			d.lines = d.top().addTo(d.lines)
			d.open = d.open[:len(d.open)-1]
		}
	}
}

// paragraph is a paragraph of a document as it is read. A text box is a paragraph inside another, so those still being read are
// kept as a stack, and the words before a box and after it stay in the one they are in.
type paragraph struct {
	text    strings.Builder
	heading int
}

// styled notes the heading level a paragraph style names.
func (p *paragraph) styled(element xml.StartElement) {
	for _, attribute := range element.Attr {
		if match := headingStyle.FindStringSubmatch(attribute.Value); match != nil {
			p.heading = 1
			if level, err := strconv.Atoi(match[2]); err == nil {
				p.heading = level
			}
		}
	}
}

// addTo adds the paragraph to the lines, when it has any words.
func (p *paragraph) addTo(lines []officeLine) []officeLine {
	if line := strings.TrimSpace(p.text.String()); line != "" {
		return append(lines, officeLine{Text: line, Heading: p.heading})
	}
	return lines
}

var slideName = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

// pptxParts is the text of each slide, the first line of it as the slide's title.
func pptxParts(parts map[string]partFile) ([]officePart, bool) {
	type slideFile struct {
		n    int
		name string
	}
	var files []slideFile
	for name := range parts {
		if match := slideName.FindStringSubmatch(name); match != nil {
			n, _ := strconv.Atoi(match[1])
			files = append(files, slideFile{n, name})
		}
	}
	// Two names can hold one number, as slide1 and slide01 do.
	sort.Slice(files, func(a, b int) bool {
		return files[a].n < files[b].n || files[a].n == files[b].n && files[a].name < files[b].name
	})
	var slides []officePart
	kept := 0
	for _, file := range files {
		reader := partReader(parts[file.name])
		if reader == nil {
			continue
		}
		slide := slideOf(reader, file.n)
		reader.Close()
		slides = append(slides, slide)
		if kept += slideBytes(slide); kept > mostOfficeText {
			parts[file.name].noteCut()
			break
		}
	}
	return slides, len(slides) > 0
}

// xlsxParts is the cells of each sheet as rows, the first rows and columns of it.
func xlsxParts(parts map[string]partFile) ([]officePart, bool) {
	shared := sharedStrings(parts["xl/sharedStrings.xml"])
	var names []string
	for name := range parts {
		if strings.HasPrefix(name, "xl/worksheets/sheet") && strings.HasSuffix(name, ".xml") {
			names = append(names, name)
		}
	}
	// Two names can hold one number, as sheet1 and sheet01 do.
	sort.Slice(names, func(a, b int) bool {
		return sheetNumber(names[a]) < sheetNumber(names[b]) || sheetNumber(names[a]) == sheetNumber(names[b]) && names[a] < names[b]
	})
	var sheets []officePart
	for _, name := range names {
		reader := partReader(parts[name])
		if reader == nil {
			continue
		}
		sheet := officePart{Title: "Sheet " + strconv.Itoa(sheetNumber(name))}
		sheet.Rows, sheet.Cut = sheetRows(reader, shared)
		reader.Close()
		sheets = append(sheets, sheet)
	}
	return sheets, len(sheets) > 0
}

func sheetNumber(name string) int {
	digits := strings.TrimSuffix(strings.TrimPrefix(name, "xl/worksheets/sheet"), ".xml")
	n, _ := strconv.Atoi(digits)
	return n
}

func sharedStrings(file partFile) []string {
	reader := partReader(file)
	if reader == nil {
		return nil
	}
	defer reader.Close()
	var all []string
	var words wordCollector
	decoder := newWalk(reader)
	for {
		token, err := decoder.Token()
		if err != nil {
			if decoder.unfinished() {
				file.noteCut()
			}
			return all
		}
		switch element := token.(type) {
		case xml.StartElement:
			if element.Name.Local == "si" {
				words.text.Reset()
			}
			words.start(element.Name.Local)
		case xml.CharData:
			words.chars(element)
		case xml.EndElement:
			words.end(element.Name.Local)
			if element.Name.Local == "si" {
				all = append(all, words.text.String())
			}
		}
	}
}

// wordCollector gathers the words of the text elements of a part, leaving out a phonetic guide, which a spreadsheet keeps beside
// the text it says how to read.
type wordCollector struct {
	text            strings.Builder
	inText, inGuide bool
}

func (w *wordCollector) start(name string) {
	w.inGuide = w.inGuide || name == "rPh"
	w.inText = name == "t"
}

func (w *wordCollector) chars(data []byte) {
	if w.inText && !w.inGuide {
		w.text.Write(data)
	}
}

func (w *wordCollector) end(name string) {
	w.inText = w.inText && name != "t"
	w.inGuide = w.inGuide && name != "rPh"
}

var cellColumn = regexp.MustCompile(`^[A-Z]+`)

func columnNumber(reference string) int {
	letters := cellColumn.FindString(reference)
	n := 0
	for _, letter := range letters {
		n = n*26 + int(letter-'A') + 1
	}
	return n - 1
}

func sheetRows(reader io.Reader, shared []string) ([][]string, bool) {
	sheet := sheetReader{shared: shared}
	decoder := newWalk(reader)
	for len(sheet.rows) < mostRows && !sheet.done {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			sheet.start(element)
		case xml.CharData:
			sheet.chars(string(element))
		case xml.EndElement:
			sheet.end(element.Name.Local)
		}
	}
	return sheet.rows, sheet.cut || decoder.unfinished() || len(sheet.rows) == mostRows && moreRows(decoder)
}

// sheetReader is where the reading of a sheet is: the rows so far, the row and cell it is in, and whether cells were left out.
type sheetReader struct {
	shared          []string
	rows            [][]string
	row             []string
	column          int
	kind            string
	inValue, inline bool
	cut, done       bool
	skipping        bool
	// crowded is a row that names more cells than are read: what the cells past that say is left out, and said to be.
	crowded bool
	// next is the column of the next cell that names none, and cell the words of the cell being read, put in its row at its end.
	next int
	// cells is how many cells of the row have begun.
	cells int
	cell  strings.Builder
}

func (s *sheetReader) start(element xml.StartElement) {
	switch element.Name.Local {
	case "row":
		s.row, s.skipping, s.crowded, s.next, s.cells = nil, false, false, 0, 0
		s.padTo(element)
	case "c":
		s.kind, s.column = "", s.next
		if s.cells++; s.cells > mostCellsInRow {
			s.crowded = true
		}
		if s.cells > 2*mostCellsInRow {
			s.cut, s.done = true, true
		}
		for _, attribute := range element.Attr {
			switch attribute.Name.Local {
			case "t":
				s.kind = attribute.Value
			case "r":
				s.column = columnNumber(attribute.Value)
			}
		}
	case "v":
		s.inValue = true
	case "t":
		s.inline = s.kind == "inlineStr"
	}
}

// padTo adds the empty rows that lie before the row it is at, as a sheet leaves out a row with nothing in it and says which row
// each is by its number. A row numbered past the rows that are drawn, or by a number that is no number, ends the reading of the sheet.
func (s *sheetReader) padTo(row xml.StartElement) {
	for _, attribute := range row.Attr {
		if attribute.Name.Local != "r" {
			continue
		}
		number, err := strconv.Atoi(attribute.Value)
		if err != nil || number > mostRows {
			s.skipping = true
			return
		}
		for len(s.rows)+1 < number {
			s.rows = append(s.rows, []string{})
		}
	}
}

func (s *sheetReader) chars(text string) {
	if !s.inValue && !s.inline {
		return
	}
	if s.skipping {
		s.cut, s.done = true, true
		return
	}
	if s.crowded {
		s.cut = true
		return
	}
	if s.column >= mostColumns {
		s.cut = true
	}
	if s.column >= 0 && s.column < mostColumns {
		s.addCellText(cellText(text, s.kind, s.shared))
	}
}

// endCell puts the words of the cell in its row, in its column, and moves on to the column after it.
// mostCellsInRow is how many cells a row may name: a row is mostColumns wide, and each cell past that is no part of what is shown.
const mostCellsInRow = 10 * mostColumns

// mostCellBytes is how much of a cell is kept: a cell, as a shared string many cells name, can be far larger than a page of the
// table shows, and what is kept is built once.
const mostCellBytes = 4 << 10

// addCellText adds to the cell being read, up to mostCellBytes of it.
func (s *sheetReader) addCellText(text string) {
	room := mostCellBytes - s.cell.Len()
	if len(text) > room {
		s.cut = true
	}
	s.cell.WriteString(startOf(text, room))
}

func (s *sheetReader) endCell() {
	if s.cell.Len() > 0 && s.column >= 0 && s.column < mostColumns {
		for len(s.row) <= s.column {
			s.row = append(s.row, "")
		}
		if len(s.row[s.column])+s.cell.Len() > mostCellBytes {
			s.cut = true
		} else {
			s.row[s.column] += s.cell.String()
		}
	}
	s.cell.Reset()
	s.next = s.column + 1
}

func (s *sheetReader) end(name string) {
	switch name {
	case "v":
		s.inValue = false
	case "t":
		s.inline = false
	case "c":
		s.endCell()
	case "row":
		if s.skipping {
			return
		}
		// A row with no cells is an empty list, as the page draws each row of the list it is sent.
		s.rows = append(s.rows, append([]string{}, s.row...))
	}
}

// moreRows says whether the sheet has a row after those read.
func moreRows(decoder *xmlWalk) bool {
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		if element, ok := token.(xml.StartElement); ok && element.Name.Local == "row" {
			return true
		}
	}
}

// slideBytes is how many bytes of words a slide holds, with what each paragraph costs.
func slideBytes(slide officePart) int {
	total := 0
	for _, line := range slide.Lines {
		total += len(line.Text) + officeLineCost
	}
	return total
}

// slideOf is the paragraphs of one slide's XML, under the title "Slide n".
func slideOf(reader io.Reader, n int) officePart {
	slide := slideReader{part: officePart{Title: "Slide " + strconv.Itoa(n)}}
	decoder := newWalk(reader)
	for {
		token, err := decoder.Token()
		if err != nil {
			slide.part.Cut = decoder.unfinished()
			return slide.part
		}
		switch element := token.(type) {
		case xml.StartElement:
			slide.start(element.Name.Local)
		case xml.CharData:
			if slide.fallbacks == 0 {
				slide.words.chars(element)
			}
		case xml.EndElement:
			slide.end(element.Name.Local)
		}
	}
}

// slideReader is where the reading of a slide is: its paragraphs so far, the words of the one being read, and how many fallbacks it
// is in; a shape written twice has the copy for readers that do not know it, in a fallback, left out.
type slideReader struct {
	part      officePart
	words     wordCollector
	fallbacks int
}

func (s *slideReader) start(name string) {
	if name == "Fallback" {
		s.fallbacks++
	}
	if s.fallbacks > 0 {
		return
	}
	switch name {
	case "p":
		s.words.text.Reset()
	case "br":
		s.words.text.WriteString("\n")
	}
	s.words.start(name)
}

func (s *slideReader) end(name string) {
	if name == "Fallback" {
		s.fallbacks--
	}
	if s.fallbacks > 0 || name == "Fallback" {
		return
	}
	s.words.end(name)
	if name == "p" {
		s.part.addParagraph(s.words.text.String())
	}
}

// addParagraph adds a paragraph's words to the slide, when it has any.
func (slide *officePart) addParagraph(words string) {
	if line := strings.TrimSpace(words); line != "" {
		slide.Lines = append(slide.Lines, officeLine{Text: line})
	}
}

// mostEntryBytes is the most a directory entry of a document is taken to take: a name, and the fields that go with it.
const mostEntryBytes = 4096

// fewEntries says whether a zip file holds at most most entries, as the record at its end says, before its directory is read into
// memory: a file that says it holds more, in the larger form or the smaller, is not read.
func fewEntries(file io.ReaderAt, size int64, most int) bool {
	const longest = 22 + 65535
	tail := make([]byte, min(size, longest))
	if _, err := file.ReadAt(tail, size-int64(len(tail))); err != nil && err != io.EOF {
		return false
	}
	at := endRecordIn(tail)
	if at < 0 {
		return false
	}
	end, ok := endOf(file, size, tail, at)
	// The reader takes entries from the directory until one is not an entry, whatever the count says. It starts the directory a size
	// before the end record, or at the offset when an entry is there; from either start the entries are counted by their headers,
	// which makes no entry of each, and a run that goes on past what is read is refused.
	room := int64(most) * mostEntryBytes
	return ok && end.count <= int64(most) && end.size <= room && end.offset <= end.at && end.at >= end.size &&
		entriesWithin(file, end.at-end.size, end.at, most) && entriesWithin(file, end.offset, end.at, most)
}

// endRecordIn is where the end record of a zip is in its tail, found as the reader finds it: the last signature at least a record
// from the end whose comment length fits what follows it; -1 for none.
func endRecordIn(tail []byte) int {
	const endRecord = 22
	for at := len(tail) - endRecord; at >= 0; at-- {
		if string(tail[at:at+4]) == "PK\x05\x06" && at+endRecord+int(binary.LittleEndian.Uint16(tail[at+20:])) <= len(tail) {
			return at
		}
	}
	return -1
}

// entriesWithin is whether the directory entries that run from a start to the end record are at most most, counted by their own
// headers. At most the room for most entries is read; a run of entries that goes on past it is refused.
func entriesWithin(file io.ReaderAt, from, until int64, most int) bool {
	const header, signature = 46, "PK\x01\x02"
	room := int64(most) * mostEntryBytes
	window := min(until-from, room)
	if from < 0 || window < 0 {
		return false
	}
	directory := make([]byte, window)
	if _, err := file.ReadAt(directory, from); err != nil && err != io.EOF {
		return false
	}
	entries, at := 0, 0
	for at+header <= len(directory) && string(directory[at:at+4]) == signature {
		if entries++; entries > most {
			return false
		}
		at += header + int(binary.LittleEndian.Uint16(directory[at+28:])) + int(binary.LittleEndian.Uint16(directory[at+30:])) +
			int(binary.LittleEndian.Uint16(directory[at+32:]))
	}
	truncated := window < until-from
	return !truncated || at < len(directory)
}

// endOf is what the end record at tail[at:] says, or, when it holds a number only the larger record can, which is how the reader
// goes looking for that record, what the larger record a locator just before it names says. The locator counts as the reader counts
// it: on the first disk of one. Without one the reader takes the numbers as they are, and so does this. It fails for a locator that
// names no larger record.
func endOf(file io.ReaderAt, size int64, tail []byte, at int) (largeEnd, bool) {
	end := largeEnd{int64(binary.LittleEndian.Uint16(tail[at+10:])), int64(binary.LittleEndian.Uint32(tail[at+12:])),
		int64(binary.LittleEndian.Uint32(tail[at+16:])), size - int64(len(tail)) + int64(at)}
	if end.count != 0xFFFF && end.size != 0xFFFF && end.offset != 0xFFFFFFFF || end.at < 20 {
		return end, true
	}
	locator := make([]byte, 20)
	if _, err := file.ReadAt(locator, end.at-20); err != nil && err != io.EOF {
		return end, true
	}
	if !bytes.HasPrefix(locator, []byte("PK\x06\x07")) || binary.LittleEndian.Uint32(locator[4:]) != 0 || binary.LittleEndian.Uint32(locator[16:]) != 1 {
		return end, true
	}
	return largerRecord(file, size, binary.LittleEndian.Uint64(locator[8:]))
}

// largeEnd is what the larger end record of a zip says: how many entries, how big the directory, where it starts, and where the record is.
type largeEnd struct{ count, size, offset, at int64 }

// largerRecord reads the zip64 end record a locator names, when it is there and says numbers a file can have.
func largerRecord(file io.ReaderAt, size int64, at uint64) (largeEnd, bool) {
	const length = 56
	if at > uint64(size)-length {
		return largeEnd{}, false
	}
	record := make([]byte, length)
	if _, err := file.ReadAt(record, int64(at)); err != nil || !bytes.HasPrefix(record, []byte("PK\x06\x06")) {
		return largeEnd{}, false
	}
	numbers := [3]uint64{binary.LittleEndian.Uint64(record[32:]), binary.LittleEndian.Uint64(record[40:]), binary.LittleEndian.Uint64(record[48:])}
	for _, number := range numbers {
		if number > uint64(size) {
			return largeEnd{}, false
		}
	}
	return largeEnd{int64(numbers[0]), int64(numbers[1]), int64(numbers[2]), int64(at)}, true
}

// cellText is what a cell's value says: the shared string it names when it is one, as the cell's kind says, and its text otherwise.
func cellText(value, kind string, shared []string) string {
	if kind != "s" {
		return value
	}
	if index, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && index >= 0 && index < len(shared) {
		return shared[index]
	}
	return value
}

// mostXMLDepth is how many elements deep a part of a document may go: a document's own are a few dozen deep, and each open element
// is held until its end.
const mostXMLDepth = 256

// xmlWalk is an XML decoder that stops at the first element deeper than mostXMLDepth.
type xmlWalk struct {
	decoder *xml.Decoder
	depth   int
	tooDeep bool
	// broken is that the part stopped being readable before its end, as a character no XML holds does.
	broken bool
	opened bool
}

func newWalk(reader io.Reader) *xmlWalk { return &xmlWalk{decoder: xml.NewDecoder(reader)} }

// Token is the next token of the part, or an error at its end or where it goes too deep.
// unfinished is that the part was read only in part: it is nested too deep, or it stopped being readable.
// closed is whether the root element has been read to its end: what follows it is no part of the text.
func (w *xmlWalk) closed() bool { return w.opened && w.depth == 0 }

func (w *xmlWalk) unfinished() bool { return w.tooDeep || w.broken }

func (w *xmlWalk) Token() (xml.Token, error) {
	if w.closed() {
		return nil, io.EOF
	}
	token, err := w.decoder.Token()
	if err != nil && err != io.EOF {
		w.broken = true
	}
	switch token.(type) {
	case xml.StartElement:
		w.opened = true
		if w.depth++; w.depth > mostXMLDepth {
			w.tooDeep = true
			return nil, errors.New("elements nested too deep")
		}
	case xml.EndElement:
		w.depth--
	}
	return token, err
}
