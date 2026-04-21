// CRC: crc-FormReader.md | Seq: seq-page-extract.md
package form

// Reader enumerates filled AcroForm fields and delivers their
// values into the content-stream pipeline. Refuses XFA-only forms;
// does not execute form JavaScript; does not modify form data.
// TODO.
type Reader struct{}
